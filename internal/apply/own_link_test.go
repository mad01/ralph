package apply

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/internal/report"
)

// skillLinkConfig is a config with one recipe-owned directory link from
// repo/source to target.
func skillLinkConfig(repo, source, target string) *config.Config {
	return &config.Config{
		DotfilesRepoPath: repo,
		Dotfiles: map[string]config.Dotfile{
			"skill": {
				Source:      source,
				Target:      target,
				Action:      config.ActionSymlinkDir,
				OwnerRecipe: "tool",
			},
		},
		LoadedRecipes: []config.LoadedRecipeInfo{{Name: "tool", DeleteBehavior: "delete"}},
	}
}

func mustRun(t *testing.T, cfg *config.Config) {
	t.Helper()
	var errOut bytes.Buffer
	rpt := &report.Report{Command: "test"}
	if _, err := Run(cfg, rpt, Options{Host: "testhost", Out: io.Discard, Err: &errOut}); err != nil {
		t.Fatalf("Run: %v\nstderr: %s", err, errOut.String())
	}
	if code := rpt.ExitCode(); code != 0 {
		t.Fatalf("Run exit code %d\nstderr: %s", code, errOut.String())
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func linkBackups(t *testing.T, target string) []string {
	t.Helper()
	baks, err := filepath.Glob(target + ".bak.*")
	if err != nil {
		t.Fatal(err)
	}
	return baks
}

// A recipe's link that changes its source between two runs is replaced with
// no backup next to it: the first run recorded the target, so the link found
// there is ralph's own.
func TestRun_LinkThatChangesSourceLeavesNoBackup(t *testing.T) {
	home := orphanHome(t)
	repo := filepath.Join(home, "repo")
	mustMkdir(t, filepath.Join(repo, "old", "skill"))
	mustMkdir(t, filepath.Join(repo, "new", "skill"))
	target := filepath.Join(home, "skills", "skill")

	mustRun(t, skillLinkConfig(repo, "old/skill", target))
	mustRun(t, skillLinkConfig(repo, "new/skill", target))

	got, err := os.Readlink(target)
	if err != nil {
		t.Fatalf("target is not a symlink: %v", err)
	}
	if want := filepath.Join(repo, "new", "skill"); got != want {
		t.Errorf("target points to %s, want %s", got, want)
	}
	if baks := linkBackups(t, target); len(baks) != 0 {
		t.Errorf("replacing ralph's own link left backups: %v", baks)
	}
}

// A link ralph never recorded is the user's own, and is still backed up.
func TestRun_LinkRalphDidNotMakeIsBackedUp(t *testing.T) {
	home := orphanHome(t)
	repo := filepath.Join(home, "repo")
	mustMkdir(t, filepath.Join(repo, "new", "skill"))
	userDir := filepath.Join(home, "my-own-skill")
	mustMkdir(t, userDir)
	target := filepath.Join(home, "skills", "skill")
	mustMkdir(t, filepath.Dir(target))
	if err := os.Symlink(userDir, target); err != nil {
		t.Fatal(err)
	}

	mustRun(t, skillLinkConfig(repo, "new/skill", target))

	baks := linkBackups(t, target)
	if len(baks) != 1 {
		t.Fatalf("got %d backups, want 1: %v", len(baks), baks)
	}
	if got, _ := os.Readlink(baks[0]); got != userDir {
		t.Errorf("backup points to %s, want the user's %s", got, userDir)
	}
}
