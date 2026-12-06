package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/fatih/color"

	"github.com/mad01/ralph/upgradenotes"
)

// Status represents the outcome of a single step.
type Status int

const (
	StatusOK Status = iota
	StatusWarn
	StatusFail
	StatusSkip
)

func (s Status) String() string {
	switch s {
	case StatusOK:
		return "OK"
	case StatusWarn:
		return "WARN"
	case StatusFail:
		return "FAIL"
	case StatusSkip:
		return "SKIP"
	default:
		return "UNKNOWN"
	}
}

// Verbosity controls how much detail PrintSummary shows.
type Verbosity int

const (
	VerbosityNormal  Verbosity = iota // show fail + warn detail lines
	VerbosityQuiet                    // show only fail detail lines, skip clean phases
	VerbosityVerbose                  // show all items including ok/skip
)

// BuildMeta is the build metadata a step probed from an installed binary, in
// the shape of the cross-tool `version -o json` contract. Fields the binary did
// not report are omitted from JSON output.
type BuildMeta struct {
	Version   string `json:"version,omitempty"`
	Commit    string `json:"commit,omitempty"`
	Tag       string `json:"tag,omitempty"`
	BuildTime string `json:"build_time,omitempty"`
}

// StepResult records the outcome of one item within a phase.
type StepResult struct {
	Name    string
	Status  Status
	Message string
	Err     error
	Recipe  string     // Owner recipe name; empty means main config
	Build   *BuildMeta // Probed build of the item's installed binary; nil when not probed
}

// Phase groups related steps (e.g. "Dotfiles", "Directories").
type Phase struct {
	Name  string
	Steps []StepResult
}

// AddOK records a successful step.
func (p *Phase) AddOK(name, msg string) {
	p.Steps = append(p.Steps, StepResult{Name: name, Status: StatusOK, Message: msg})
}

// AddFail records a failed step.
func (p *Phase) AddFail(name, msg string, err error) {
	p.Steps = append(p.Steps, StepResult{Name: name, Status: StatusFail, Message: msg, Err: err})
}

// AddWarn records a warning step.
func (p *Phase) AddWarn(name, msg string) {
	p.Steps = append(p.Steps, StepResult{Name: name, Status: StatusWarn, Message: msg})
}

// AddSkip records a skipped step.
func (p *Phase) AddSkip(name, msg string) {
	p.Steps = append(p.Steps, StepResult{Name: name, Status: StatusSkip, Message: msg})
}

// AddResult records a step with explicit recipe ownership.
func (p *Phase) AddResult(name, recipe string, status Status, msg string, err error) {
	p.Steps = append(
		p.Steps,
		StepResult{Name: name, Status: status, Message: msg, Err: err, Recipe: recipe},
	)
}

// AddStep records a fully-formed step, for the callers that carry more than
// AddResult's fields (currently the doctor checks that attach a probed Build).
func (p *Phase) AddStep(s StepResult) {
	p.Steps = append(p.Steps, s)
}

// Counts returns the number of steps in each status.
func (p *Phase) Counts() (ok, warn, fail, skip int) {
	for _, s := range p.Steps {
		switch s.Status {
		case StatusOK:
			ok++
		case StatusWarn:
			warn++
		case StatusFail:
			fail++
		case StatusSkip:
			skip++
		}
	}
	return
}

// Report collects results across all phases for a command run.
type Report struct {
	Command string
	Phases  []*Phase
	// UpgradeNotes holds, per recipe source that moved during the run, the
	// upgrade notes the move brought. Sources that brought none are left out.
	UpgradeNotes []SourceNotes
}

// SourceNotes is the upgrade notes one recipe source brought when it moved
// to another commit during a run.
type SourceNotes struct {
	Source string
	Notes  []upgradenotes.Note
}

// AddPhase starts tracking a new phase and returns a handle to it. Phases are
// stored by pointer, so the handle stays valid when later phases are added.
func (r *Report) AddPhase(name string) *Phase {
	p := &Phase{Name: name}
	r.Phases = append(r.Phases, p)
	return p
}

// HasFailures returns true if any step has StatusFail.
func (r *Report) HasFailures() bool {
	for i := range r.Phases {
		for _, s := range r.Phases[i].Steps {
			if s.Status == StatusFail {
				return true
			}
		}
	}
	return false
}

// HasWarnings returns true if any step has StatusWarn.
func (r *Report) HasWarnings() bool {
	for i := range r.Phases {
		for _, s := range r.Phases[i].Steps {
			if s.Status == StatusWarn {
				return true
			}
		}
	}
	return false
}

// TotalCounts returns aggregate counts across all phases.
func (r *Report) TotalCounts() (ok, warn, fail, skip int) {
	for i := range r.Phases {
		o, w, f, s := r.Phases[i].Counts()
		ok += o
		warn += w
		fail += f
		skip += s
	}
	return
}

// ExitCode returns 0 for clean, 1 for failures, 2 for warnings-only.
func (r *Report) ExitCode() int {
	if r.HasFailures() {
		return 1
	}
	if r.HasWarnings() {
		return 2
	}
	return 0
}

// JSONStep is the machine-readable projection of a StepResult. Status is a
// stable lowercase token ("ok"|"warn"|"fail"|"skip"); Error is the rendered
// step error and is omitted when there is none. Build carries the metadata
// probed from the item's installed binary and is omitted when nothing was
// probed.
type JSONStep struct {
	Name    string     `json:"name"`
	Status  string     `json:"status"`
	Message string     `json:"message"`
	Recipe  string     `json:"recipe"`
	Error   string     `json:"error,omitempty"`
	Build   *BuildMeta `json:"build,omitempty"`
}

// JSONPhase is the machine-readable projection of a Phase.
type JSONPhase struct {
	Name  string     `json:"name"`
	Steps []JSONStep `json:"steps"`
}

// JSONReport is the stable, machine-readable view of a run. It is decoupled
// from the internal structs on purpose so output field names/casing don't
// drift with refactors — integration tests and scripts assert on this shape.
type JSONReport struct {
	Command string `json:"command"`
	DryRun  bool   `json:"dry_run"`
	Summary struct {
		OK       int `json:"ok"`
		Warnings int `json:"warnings"`
		Failed   int `json:"failed"`
		Skipped  int `json:"skipped"`
	} `json:"summary"`
	Phases   []JSONPhase `json:"phases"`
	ExitCode int         `json:"exit_code"`
	// UpgradeNotes is left out when no recipe source brought a note.
	UpgradeNotes []JSONSourceNotes `json:"upgrade_notes,omitempty"`
}

// JSONSourceNotes is the machine-readable projection of SourceNotes.
type JSONSourceNotes struct {
	Source string     `json:"source"`
	Notes  []JSONNote `json:"notes"`
}

// JSONNote is one upgrade note in machine-readable output: in the run report
// and in the document of `ralph notes show -o json`.
type JSONNote struct {
	ID         string   `json:"id"`
	Date       string   `json:"date"`
	Components []string `json:"components"`
	Since      []string `json:"since"`
	Title      string   `json:"title"`
	Change     string   `json:"change"`
	Run        string   `json:"run"`
	Verify     string   `json:"verify"`
}

// JSONNotes returns the machine-readable projection of notes, in their order.
// No notes give an empty slice, so the JSON holds [] and not null.
func JSONNotes(notes []upgradenotes.Note) []JSONNote {
	out := make([]JSONNote, 0, len(notes))
	for _, n := range notes {
		out = append(out, JSONNote{
			ID: n.ID, Date: n.Date, Components: n.Components, Since: n.Since,
			Title: n.Title, Change: n.Change, Run: n.Run, Verify: n.Verify,
		})
	}
	return out
}

// jsonStatus maps a Status to its stable lowercase token.
func jsonStatus(s Status) string {
	return strings.ToLower(s.String())
}

// ToJSON builds the machine-readable projection of the report. dryRun records
// whether the run only previewed changes.
func (r *Report) ToJSON(dryRun bool) JSONReport {
	jr := JSONReport{Command: r.Command, DryRun: dryRun}
	ok, warn, fail, skip := r.TotalCounts()
	jr.Summary.OK, jr.Summary.Warnings, jr.Summary.Failed, jr.Summary.Skipped = ok, warn, fail, skip
	jr.ExitCode = r.ExitCode()

	jr.Phases = make([]JSONPhase, 0, len(r.Phases))
	for i := range r.Phases {
		p := r.Phases[i]
		jp := JSONPhase{Name: p.Name, Steps: make([]JSONStep, 0, len(p.Steps))}
		for _, s := range p.Steps {
			js := JSONStep{
				Name:    s.Name,
				Status:  jsonStatus(s.Status),
				Message: s.Message,
				Recipe:  s.Recipe,
				Build:   s.Build,
			}
			if s.Err != nil {
				js.Error = s.Err.Error()
			}
			jp.Steps = append(jp.Steps, js)
		}
		jr.Phases = append(jr.Phases, jp)
	}
	for _, sn := range r.UpgradeNotes {
		jr.UpgradeNotes = append(jr.UpgradeNotes,
			JSONSourceNotes{Source: sn.Source, Notes: JSONNotes(sn.Notes)})
	}
	return jr
}

// WriteJSON marshals the report's machine-readable projection to w as indented
// JSON with a trailing newline.
func (r *Report) WriteJSON(w io.Writer, dryRun bool) error {
	b, err := json.MarshalIndent(r.ToJSON(dryRun), "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = w.Write(b)
	return err
}

// PrintSummary writes the end-of-run summary to w.
func (r *Report) PrintSummary(w io.Writer, v Verbosity) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "--- Summary ---")
	fmt.Fprintln(w)

	totalOK, totalWarn, totalFail, totalSkip := 0, 0, 0, 0

	for i := range r.Phases {
		p := r.Phases[i]
		ok, warn, fail, skip := p.Counts()
		totalOK += ok
		totalWarn += warn
		totalFail += fail
		totalSkip += skip

		// In quiet mode, skip phases with no failures.
		if v == VerbosityQuiet && fail == 0 {
			continue
		}
		// In normal mode, skip phases with no issues.
		if v == VerbosityNormal && fail == 0 && warn == 0 {
			continue
		}

		// Print phase count line.
		fmt.Fprintf(w, "%s: %s\n", p.Name, formatCounts(ok, warn, fail, skip))

		// Print detail lines based on verbosity.
		// Normal: FAIL + WARN + SKIP.
		// Verbose: everything including OK.
		// Quiet: FAIL only (warnings and skips suppressed, clean phases skipped above).
		for _, s := range p.Steps {
			switch {
			case s.Status == StatusFail:
				fmt.Fprintf(w, "  %s %s: %s\n", color.RedString("FAIL"), s.Name, s.Message)
			case s.Status == StatusWarn && v != VerbosityQuiet:
				fmt.Fprintf(
					w,
					"  %s %s: %s\n",
					color.YellowString("WARN"),
					s.Name,
					s.Message,
				)
			case s.Status == StatusSkip && v != VerbosityQuiet:
				fmt.Fprintf(w, "  %s %s: %s\n", color.CyanString("SKIP"), s.Name, s.Message)
			case s.Status == StatusOK && v == VerbosityVerbose:
				if s.Message != "" {
					fmt.Fprintf(
						w,
						"  %s %s: %s\n",
						color.GreenString("OK"),
						s.Name,
						s.Message,
					)
				} else {
					fmt.Fprintf(w, "  %s %s\n", color.GreenString("OK"), s.Name)
				}
			}
		}
	}

	// Totals line.
	fmt.Fprintln(w)
	parts := []string{color.GreenString("%d ok", totalOK)}
	if totalWarn > 0 {
		parts = append(parts, color.YellowString("%d warnings", totalWarn))
	}
	if totalFail > 0 {
		parts = append(parts, color.RedString("%d failed", totalFail))
	}
	if totalSkip > 0 {
		parts = append(parts, color.CyanString("%d skipped", totalSkip))
	}
	fmt.Fprintln(w, strings.Join(parts, "  "))

	if r.HasFailures() {
		_, _ = color.New(color.FgRed).Fprintln(w, "Some items failed. Review the details above.")
	} else if r.HasWarnings() {
		_, _ = color.New(color.FgYellow).Fprintln(w, "Completed with warnings.")
	}
}

// recipeGroup holds the aggregated steps for a single recipe.
type recipeGroup struct {
	name  string
	steps []StepResult
	ok    int
	warn  int
	fail  int
	skip  int
}

func (g *recipeGroup) hasIssues() bool {
	return g.warn > 0 || g.fail > 0
}

func (g *recipeGroup) add(s StepResult) {
	g.steps = append(g.steps, s)
	switch s.Status {
	case StatusOK:
		g.ok++
	case StatusWarn:
		g.warn++
	case StatusFail:
		g.fail++
	case StatusSkip:
		g.skip++
	}
}

// doctorGroups groups every step for the doctor summary. A step a recipe owns
// goes under the recipe's name. A step no recipe owns (an item straight from
// config.toml, or one of ralph's own checks) goes under the phase that
// checked it, so a dotfile warning reads under "Dotfiles", not under a
// catch-all header. Phase groups come first in phase order, then recipes
// sorted by name.
func (r *Report) doctorGroups() []*recipeGroup {
	byKey := make(map[string]*recipeGroup)
	var phaseKeys, recipeKeys []string
	for i := range r.Phases {
		for _, s := range r.Phases[i].Steps {
			key, name := "recipe:"+s.Recipe, s.Recipe
			if s.Recipe == "" {
				key, name = "phase:"+r.Phases[i].Name, r.Phases[i].Name
			}
			g, exists := byKey[key]
			if !exists {
				g = &recipeGroup{name: name}
				byKey[key] = g
				if s.Recipe == "" {
					phaseKeys = append(phaseKeys, key)
				} else {
					recipeKeys = append(recipeKeys, key)
				}
			}
			g.add(s)
		}
	}
	sort.Strings(recipeKeys)
	groups := make([]*recipeGroup, 0, len(byKey))
	for _, key := range append(phaseKeys, recipeKeys...) {
		groups = append(groups, byKey[key])
	}
	return groups
}

// PrintDoctorSummary writes a recipe-grouped doctor summary (see doctorGroups).
// In default mode (showAll=false), only problem groups are expanded.
// In showAll mode, all groups show their items.
func (r *Report) PrintDoctorSummary(w io.Writer, v Verbosity, showAll bool) {
	groups := r.doctorGroups()

	totalOK, totalWarn, totalFail, _ := r.TotalCounts()
	hasIssues := totalWarn > 0 || totalFail > 0

	// All healthy: one line
	if !hasIssues && !showAll {
		fmt.Fprintf(w, "Your dotfiles are ready to ralph. %s\n", color.GreenString("✓"))
		return
	}

	if hasIssues {
		fmt.Fprintln(w, "Your dotfiles have issues:")
		fmt.Fprintln(w)
	}

	for _, g := range groups {
		name := g.name

		if v == VerbosityQuiet && !g.hasIssues() {
			continue
		}

		if g.hasIssues() {
			fmt.Fprintf(
				w,
				"  %s %s\n",
				color.RedString("✗"),
				color.New(color.Bold).Sprint(name),
			)
		} else {
			if showAll {
				fmt.Fprintf(w, "  %s %s (%d items)\n", color.GreenString("✓"), color.New(color.Bold).Sprint(name), len(g.steps))
			} else {
				fmt.Fprintf(w, "  %s %s\n", color.GreenString("✓"), name)
			}
		}

		// Show item details
		expand := showAll || g.hasIssues()
		if expand {
			for _, s := range g.steps {
				switch {
				case s.Status == StatusFail:
					fmt.Fprintf(
						w,
						"    %s %s: %s\n",
						color.RedString("FAIL"),
						s.Name,
						s.Message,
					)
				case s.Status == StatusWarn && v != VerbosityQuiet:
					fmt.Fprintf(
						w,
						"    %s %s: %s\n",
						color.YellowString("WARN"),
						s.Name,
						s.Message,
					)
				case s.Status == StatusSkip && v != VerbosityQuiet:
					fmt.Fprintf(
						w,
						"    %s %s: %s\n",
						color.CyanString("SKIP"),
						s.Name,
						s.Message,
					)
				case s.Status == StatusOK && showAll:
					if s.Message != "" {
						fmt.Fprintf(
							w,
							"    %s  %s: %s\n",
							color.GreenString("OK"),
							s.Name,
							s.Message,
						)
					} else {
						fmt.Fprintf(w, "    %s  %s\n", color.GreenString("OK"), s.Name)
					}
				}
			}
		}
	}

	fmt.Fprintln(w)
	parts := []string{color.GreenString("%d ok", totalOK)}
	if totalWarn > 0 {
		parts = append(parts, color.YellowString("%d warnings", totalWarn))
	}
	if totalFail > 0 {
		parts = append(parts, color.RedString("%d failed", totalFail))
	}
	fmt.Fprintln(w, strings.Join(parts, "  "))
}

// formatCounts builds a compact "N ok, N warn, N fail, N skip" string,
// omitting zero-value categories.
func formatCounts(ok, warn, fail, skip int) string {
	var parts []string
	if ok > 0 {
		parts = append(parts, color.GreenString("%d ok", ok))
	}
	if warn > 0 {
		parts = append(parts, color.YellowString("%d warn", warn))
	}
	if fail > 0 {
		parts = append(parts, color.RedString("%d fail", fail))
	}
	if skip > 0 {
		parts = append(parts, color.CyanString("%d skip", skip))
	}
	if len(parts) == 0 {
		return "nothing to report"
	}
	return strings.Join(parts, ", ")
}
