package commands

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/fatih/color"
	"github.com/mad01/ralph/internal/apply"
	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/internal/gitutil"
	"github.com/mad01/ralph/internal/hooks"
	"github.com/mad01/ralph/internal/lockfile"
	"github.com/mad01/ralph/internal/packages"
	"github.com/mad01/ralph/internal/progress"
	"github.com/mad01/ralph/internal/report"
)

// applyCommand describes one run of `ralph up` or `ralph apply`.
type applyCommand struct {
	name        string // report command name: "up" or "apply"
	header      string // first line printed, before the dry-run banner
	resetBuilds bool   // --reset-builds: clear all build state first
	sync        bool   // run the sync sequence before the apply sequence
	// opts carries the command's own flags; runApplyCommand fills in the
	// global flags, the host, the sync outcome and the writers.
	opts apply.Options
}

// runApplyCommand is the body of `ralph up` and `ralph apply`. It holds the
// run lock, migrates a legacy config, loads the config, runs the sync
// sequence when c.sync is set, then the apply sequence (apply.Run), and
// prints the end-of-run report. It returns the error the command exits with.
func runApplyCommand(c applyCommand) error {
	runLock, err := acquireRunLock(dryRun)
	if err != nil {
		return err
	}
	defer func() { _ = runLock.Release() }()

	w := verboseWriter(verbose, dryRun)
	startRun(c.header)
	rpt := &report.Report{Command: c.name}
	if c.resetBuilds {
		if err := resetBuildState(w); err != nil {
			return err
		}
	}
	cfg, err := loadConfigOrReport(rpt)
	if err != nil {
		return err
	}
	host := config.GetCurrentHost()
	syncFailed := false
	if c.sync {
		cfg, syncFailed = syncAndReload(w, cfg, host, rpt)
	}

	opts := c.opts
	opts.Host = host
	opts.DryRun = dryRun
	opts.Verbose = verbose
	opts.SyncFailed = syncFailed
	opts.Out = w
	opts.Err = os.Stderr
	res, err := apply.Run(cfg, rpt, opts)
	collectUpgradeNotes(rpt, cfg.SourceMoves)
	finishReport(rpt, res.Caveats, dryRun, verbose)
	if err != nil {
		return err
	}
	if code := rpt.ExitCode(); code != 0 {
		return &ExitError{Code: code}
	}
	return nil
}

// acquireRunLock takes the run lock that keeps up, apply, sync and clean from
// running side by side. A dry run takes it without creating the lock file, so
// it writes nothing, yet still fails fast while a real run holds it.
func acquireRunLock(isDryRun bool) (*lockfile.Lock, error) {
	if isDryRun {
		return lockfile.AcquireExisting()
	}
	return lockfile.Acquire()
}

// startRun migrates a legacy dotter config, then prints the run header and,
// on a dry run, the dry-run banner.
func startRun(header string) {
	if err := config.MigrateFromLegacy(uiOut()); err != nil {
		fmt.Fprintln(os.Stderr, color.YellowString("Warning: legacy migration failed: %v", err))
	}
	fmt.Fprintln(uiOut(), header)
	if dryRun {
		printDryRunBanner(uiOut())
	}
}

// resetBuildState clears all build state for --reset-builds; a dry run only
// says it would.
func resetBuildState(w io.Writer) error {
	if dryRun {
		fmt.Fprintln(w, "[DRY RUN] Would reset all build state.")
		return nil
	}
	if err := hooks.ResetBuildState(uiOut()); err != nil {
		fmt.Fprintln(os.Stderr, color.RedString("Error resetting build state: %v", err))
		return fmt.Errorf("failed to reset build state: %w", err)
	}
	return nil
}

// loadConfigOrReport loads the config. On failure it records the error in rpt
// and prints the end-of-run report before returning it.
func loadConfigOrReport(rpt *report.Report) (*config.Config, error) {
	cfg, err := loadRunConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, color.RedString("Error loading configuration: %v", err))
		rpt.AddPhase("Configuration").AddFail("config", "failed to load", err)
		finishReport(rpt, nil, dryRun, verbose)
		return nil, fmt.Errorf("failed to load configuration: %w", err)
	}
	return cfg, nil
}

// loadRunConfig loads the config for up, apply, sync and clean. A dry run
// loads it read-only, so a preview never clones a recipe source or moves one
// to its pinned ref.
func loadRunConfig() (*config.Config, error) {
	return config.LoadConfigWithOptions(config.LoadOptions{ReadOnly: dryRun})
}

// syncAndReload runs the sync sequence for `ralph up`. When the pull advanced
// the dotfiles repo or a recipe source, the recipes and config on disk changed
// under this process, so it reloads the config and this same run applies the
// just-pulled state (otherwise cross-machine edits land one `ralph up` late).
// It returns the config to apply and whether a sync step failed.
func syncAndReload(
	w io.Writer,
	cfg *config.Config,
	host string,
	rpt *report.Report,
) (*config.Config, bool) {
	before := syncFingerprint(cfg)
	failed := !runSyncSequence(w, cfg, host, syncOptions{}, rpt)
	if syncFingerprint(cfg) == before {
		return cfg, failed
	}
	reloaded, err := loadRunConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, color.YellowString(
			"Warning: dotfiles repo or a recipe source updated but config reload failed; applying pre-pull config: %v",
			err,
		))
		return cfg, failed
	}
	fmt.Fprintln(
		w,
		color.CyanString("Dotfiles repo or recipe source advanced during sync; reloaded config."),
	)
	// The reload finds the sources already moved, so keep the moves the first
	// load and the pull recorded.
	reloaded.SourceMoves = slices.Concat(cfg.SourceMoves, reloaded.SourceMoves)
	return reloaded, failed
}

// dotfilesRepoHead returns the dotfiles repo's current HEAD commit, or "" if it
// can't be determined (path missing, not a git repo). Used to detect whether the
// sync sequence advanced the repo so the config can be reloaded.
func dotfilesRepoHead(cfg *config.Config) string {
	expanded, err := config.ExpandPath(cfg.DotfilesRepoPath)
	if err != nil {
		return ""
	}
	return gitutil.GetGitHash(expanded)
}

// syncOptions narrows the sync sequence the way `ralph sync` flags can. The
// zero value is the full sync `ralph up` runs.
type syncOptions struct {
	noPull      bool   // sync --no-pull: leave the dotfiles repo and recipe sources as they are
	onlyPackage string // sync --package: sync just this package
}

// runSyncSequence pulls the dotfiles repo, then the update=true recipe
// sources, then clones or pulls remote packages, recording each step in rpt.
// It returns false when any step failed.
func runSyncSequence(
	w io.Writer,
	cfg *config.Config,
	host string,
	opts syncOptions,
	rpt *report.Report,
) bool {
	ok := pullDotfilesRepo(w, cfg, opts.noPull, rpt.AddPhase("Dotfiles repo"))
	if !opts.noPull && len(cfg.RecipeSources) > 0 {
		srcOK := syncRecipeSources(w, cfg, rpt.AddPhase("Recipe sources"), dryRun)
		syncStatusLine("Recipe sources", srcOK)
		ok = ok && srcOK
	}
	if len(cfg.Packages) > 0 {
		pkgOK := syncPackages(w, cfg, host, opts.onlyPackage, rpt.AddPhase("Packages (sync)"))
		ok = ok && pkgOK
	}
	return ok
}

// pullDotfilesRepo pulls the dotfiles repo into phase, or records the skip
// when skip is set. It returns false when the pull failed.
func pullDotfilesRepo(w io.Writer, cfg *config.Config, skip bool, phase *report.Phase) bool {
	ok := true
	if skip {
		fmt.Fprintf(w, "  Skipping dotfiles repo pull (--no-pull)\n")
		phase.AddSkip("dotfiles-repo", "skipped (--no-pull)")
	} else {
		ok = pullDotfiles(w, cfg, phase)
	}
	syncStatusLine("Dotfiles repo", ok)
	return ok
}

// pullDotfiles runs git pull in the dotfiles repo and records the outcome.
func pullDotfiles(w io.Writer, cfg *config.Config, phase *report.Phase) bool {
	repoPath, err := config.ExpandPath(cfg.DotfilesRepoPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, color.RedString("Error expanding dotfiles_repo_path: %v", err))
		phase.AddFail("dotfiles-repo", "failed to expand path", err)
		return false
	}
	fmt.Fprintf(w, "  Pulling dotfiles repo: %s\n", repoPath)
	if err := packages.GitPull(context.Background(), w, repoPath, dryRun, verbose); err != nil {
		fmt.Fprintln(os.Stderr, color.RedString("Error pulling dotfiles repo: %v", err))
		phase.AddFail("dotfiles-repo", "pull failed", err)
		return false
	}
	msg := "pulled"
	if dryRun {
		msg = "[DRY RUN] would pull"
	}
	phase.AddOK("dotfiles-repo", msg)
	return true
}

// syncPackages clones or pulls the configured packages (only the named one
// when only is set) and records each result in phase. It returns false when a
// package failed or only names no configured package.
func syncPackages(w io.Writer, cfg *config.Config, host, only string, phase *report.Phase) bool {
	if unknownPackage(cfg, only) {
		fmt.Fprintln(os.Stderr, color.RedString("Package '%s' not found in configuration", only))
		phase.AddFail(only, "not found in configuration", nil)
		return false
	}
	opts := packages.SyncOptions{DryRun: dryRun, SpecificPackage: only, Verbose: verbose}
	results := packages.SyncPackages(
		context.Background(), w, cfg.Packages, cfg.PackagesDir, host, cfg.Profiles, opts,
	)
	ok := true
	for _, r := range results {
		switch r.Action {
		case packages.SyncError:
			fmt.Fprintln(os.Stderr, color.RedString("  %s: %s: %v", r.Name, r.Message, r.Err))
			phase.AddFail(r.Name, r.Message, r.Err)
			ok = false
		case packages.SyncSkipped:
			phase.AddSkip(r.Name, r.Message)
		default:
			fmt.Fprintf(w, "  %s: %s\n", r.Name, r.Message)
			phase.AddOK(r.Name, r.Message)
		}
	}
	return ok
}

// unknownPackage reports whether name, the package `ralph sync --package`
// asks for, is set while cfg has packages and none of them is name. With no
// packages configured the package step does not run, so no name is unknown.
func unknownPackage(cfg *config.Config, name string) bool {
	_, known := cfg.Packages[name]
	return name != "" && len(cfg.Packages) > 0 && !known
}

// syncStatusLine prints a one-line sync step status unless verbose or
// dry-run output already shows the step.
func syncStatusLine(label string, ok bool) {
	if !verbose && !dryRun {
		progress.StatusLine(label, ok)
	}
}
