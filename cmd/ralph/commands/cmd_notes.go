package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/upgradenotes"
	"github.com/spf13/cobra"
)

// defaultUpgradePage is the file ralph notes generate writes by default.
const defaultUpgradePage = "docs/UPGRADING.md"

var (
	notesDir        string
	notesComponents []string
	notesSource     string
	notesComponent  string
	notesFrom       string
	notesTo         string
	notesOut        string
	notesCheckPage  bool
)

var notesCmd = &cobra.Command{
	Use:   "notes",
	Short: "Check, list and render upgrade notes",
	Long: `Works with upgrade notes. An upgrade note is one YAML file per change that
tells a user what to run after an update: its date, the components it touches,
the first release of each component that carries it, and its Change, Run and
Verify text. Every subcommand reads the folder --dir names, relative to the
working directory.`,
}

var notesCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Check the note files against the note form",
	Long: `Loads every note file in the folder and checks it against the note form.
Prints each problem on its own line and exits 1 when there is one. A file that
does not parse is named in the error and exits 1 too. --components lists the
component names that can be released; a since item that names another
component is a problem.`,
	Args: cobra.NoArgs,
	RunE: runNotesCheck,
}

var notesShowCmd = &cobra.Command{
	Use:   "show",
	Short: "List upgrade notes, newest first",
	Long: `Lists upgrade notes, newest first, with their Change, Run and Verify text
ready to copy. With --component it lists the notes of that component released
after --from and up to --to; a note no release carries yet counts only when
--to is not set. --source reads the notes folder in the checkout of a
configured recipe source instead of --dir, and never clones, fetches or moves
the source. Use -o json for machine-readable output.`,
	Args: cobra.NoArgs,
	RunE: runNotesShow,
}

var notesGenerateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Write the upgrade page from the note files",
	Long: `Builds the upgrade page from the note files, _header.md and _legacy.md in
the folder, and writes it to --out. Refuses to write when a note departs from
the note form, and prints the problems. With --check it writes nothing and
exits 1 when the page on disk differs from what it would write. Honors the
global --dry-run flag.`,
	Args: cobra.NoArgs,
	RunE: runNotesGenerate,
}

var notesFillCmd = &cobra.Command{
	Use:   "fill <component> <version>",
	Short: "Write a release into the notes that say <component> unreleased",
	Long: `Replaces the since item "<component> unreleased" with "<component> <version>"
in every note file of the folder and keeps every other byte as it was. The
version is X.Y.Z, with or without a leading v. Only a file that changes is
written back. When any file cannot be filled, no file is written. Honors the
global --dry-run flag.`,
	Args: cobra.ExactArgs(2),
	RunE: runNotesFill,
}

func runNotesCheck(_ *cobra.Command, _ []string) error {
	_, notes, err := loadNotes(notesDir)
	if err != nil {
		return err
	}
	opts := upgradenotes.CheckOptions{Components: notesComponents}
	if problems := upgradenotes.Check(notes, opts); len(problems) > 0 {
		printProblems(notesDir, problems)
		return fmt.Errorf("%s in %s", countOf(len(problems), "problem", "problems"), notesDir)
	}
	fmt.Printf("%s in %s, no problems.\n", noteCount(len(notes)), notesDir)
	return nil
}

func runNotesShow(cmd *cobra.Command, _ []string) error {
	if err := checkShowFlags(cmd); err != nil {
		return err
	}
	dir, where, err := showFolder()
	if err != nil {
		return err
	}
	_, notes, err := loadNotes(dir)
	if err != nil {
		return err
	}
	picked, err := pickNotes(notes)
	if err != nil {
		return err
	}
	if outputJSON() {
		return printNotesJSON(picked)
	}
	printNotesText(picked, showScope(where))
	return nil
}

func runNotesGenerate(_ *cobra.Command, _ []string) error {
	page, count, err := buildPage(notesDir)
	if err != nil {
		return err
	}
	current, err := os.ReadFile(notesOut)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading %s: %w", notesOut, err)
	}
	upToDate := err == nil && bytes.Equal(current, page)
	from := noteCount(count) + " in " + notesDir
	switch {
	case notesCheckPage && !upToDate:
		return fmt.Errorf("%s differs from the page the %s give; run ralph notes generate",
			notesOut, from)
	case upToDate:
		fmt.Printf("%s is up to date with the %s.\n", notesOut, from)
		return nil
	case dryRun:
		fmt.Printf("Would write %s from the %s.\n", notesOut, from)
		return nil
	}
	if err := os.WriteFile(notesOut, page, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", notesOut, err)
	}
	fmt.Printf("Wrote %s from the %s.\n", notesOut, from)
	return nil
}

func runNotesFill(_ *cobra.Command, args []string) error {
	component, release := args[0], args[1]
	// Fill checks its arguments before it reads the file, so empty input
	// checks them once, even for a folder with no note files.
	if _, _, err := upgradenotes.Fill(nil, component, release); err != nil {
		return err
	}
	paths, err := noteFiles(notesDir)
	if err != nil {
		return err
	}
	filled, err := fillNotes(paths, component, release)
	if err != nil {
		return err
	}
	if err := writeFilled(filled); err != nil {
		return err
	}
	printFillSummary(len(filled), len(paths), component)
	return nil
}

// loadNotes opens dir as a notes folder and loads its notes. The error names
// each file that fails to parse, one line per file.
func loadNotes(dir string) (fs.FS, []upgradenotes.Note, error) {
	fsys, err := notesFolder(dir)
	if err != nil {
		return nil, nil, err
	}
	notes, err := upgradenotes.Load(fsys)
	if err != nil {
		return nil, nil, fmt.Errorf("loading upgrade notes from %s:\n%w", dir, err)
	}
	return fsys, notes, nil
}

// notesFolder returns dir as an fs.FS, or an error that names dir when it is
// missing or not a folder.
func notesFolder(dir string) (fs.FS, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("upgrade notes folder: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("upgrade notes folder %s is not a folder", dir)
	}
	return os.DirFS(dir), nil
}

// printProblems prints each problem on its own line, the file named by its
// path under dir.
func printProblems(dir string, problems []upgradenotes.Problem) {
	for _, p := range problems {
		if p.File != "" {
			p.File = filepath.Join(dir, p.File)
		}
		fmt.Println(p)
	}
}

// countOf returns "1 <one>" or "<n> <many>".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// noteCount returns "1 upgrade note" or "<n> upgrade notes".
func noteCount(n int) string {
	return countOf(n, "upgrade note", "upgrade notes")
}

// checkShowFlags rejects the flag sets show cannot honour.
func checkShowFlags(cmd *cobra.Command) error {
	if notesSource != "" && cmd.Flags().Changed("dir") {
		return errors.New("--dir and --source cannot be used together")
	}
	if notesComponent == "" && (notesFrom != "" || notesTo != "") {
		return errors.New("--from and --to need --component")
	}
	return nil
}

// showFolder returns the notes folder show reads and the name show gives it:
// --dir as given, or the notes folder of the --source recipe source.
func showFolder() (dir, where string, err error) {
	if notesSource == "" {
		return notesDir, notesDir, nil
	}
	// Listing notes writes nothing: no recipe source is cloned, fetched or moved.
	cfg, err := config.LoadConfigWithOptions(config.LoadOptions{ReadOnly: true})
	if err != nil {
		return "", "", fmt.Errorf("loading configuration: %w", err)
	}
	dir, err = sourceNotesDir(cfg, notesSource)
	return dir, "recipe source " + notesSource, err
}

// sourceNotesDir returns the upgrade notes folder in the cached checkout of
// the recipe source cfg calls name. It only reads: a source that is not
// cloned is an error, not a clone.
func sourceNotesDir(cfg *config.Config, name string) (string, error) {
	i := slices.IndexFunc(cfg.RecipeSources, func(s config.RecipeSource) bool {
		return s.Name == name
	})
	if i < 0 {
		return "", fmt.Errorf("no recipe source named %q in the config (configured: %s)",
			name, sourceNames(cfg.RecipeSources))
	}
	sourcesDir, err := config.SourcesDir()
	if err != nil {
		return "", err
	}
	checkout := config.SourceCheckoutPath(sourcesDir, cfg.RecipeSources[i])
	if _, err := os.Stat(checkout); err != nil {
		return "", fmt.Errorf("recipe source %q is not cloned at %s; run ralph up to clone it",
			name, checkout)
	}
	dir := filepath.Join(checkout, upgradenotes.DefaultDir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("recipe source %q has no upgrade notes folder at %s", name, dir)
	}
	return dir, nil
}

// sourceNames returns the names of sources joined by commas, or "none".
func sourceNames(sources []config.RecipeSource) string {
	if len(sources) == 0 {
		return "none"
	}
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, s.Name)
	}
	return strings.Join(names, ", ")
}

// pickNotes returns the notes show lists, newest first: the notes of
// --component in the --from and --to range, or every note.
func pickNotes(notes []upgradenotes.Note) ([]upgradenotes.Note, error) {
	if notesComponent != "" {
		r := upgradenotes.Range{Component: notesComponent, From: notesFrom, To: notesTo}
		return upgradenotes.InRange(notes, r)
	}
	// Load returns the notes by file name, and a stable sort keeps that order
	// within a date, as InRange does.
	all := slices.Clone(notes)
	slices.SortStableFunc(all, func(a, b upgradenotes.Note) int {
		return strings.Compare(b.Date, a.Date)
	})
	return all, nil
}

// showScope says what show lists, as in "for belt after 2.28.0 up to 2.29.0
// in docs/upgrade-notes".
func showScope(where string) string {
	var parts []string
	if notesComponent != "" {
		parts = append(parts, "for "+notesComponent)
	}
	if notesFrom != "" {
		parts = append(parts, "after "+notesFrom)
	}
	if notesTo != "" {
		parts = append(parts, "up to "+notesTo)
	}
	return strings.Join(append(parts, "in "+where), " ")
}

func printNotesText(notes []upgradenotes.Note, scope string) {
	if len(notes) == 0 {
		fmt.Printf("No upgrade notes %s.\n", scope)
		return
	}
	fmt.Print(upgradenotes.List(noteCount(len(notes))+" "+scope+":", notes))
}

// noteJSON is one note in the -o json document of notes show.
type noteJSON struct {
	ID         string   `json:"id"`
	Date       string   `json:"date"`
	Components []string `json:"components"`
	Since      []string `json:"since"`
	Title      string   `json:"title"`
	Change     string   `json:"change"`
	Run        string   `json:"run"`
	Verify     string   `json:"verify"`
}

func printNotesJSON(notes []upgradenotes.Note) error {
	doc := struct {
		Notes []noteJSON `json:"notes"`
	}{Notes: make([]noteJSON, 0, len(notes))}
	for _, n := range notes {
		doc.Notes = append(doc.Notes, noteJSON{
			ID: n.ID, Date: n.Date, Components: n.Components, Since: n.Since,
			Title: n.Title, Change: n.Change, Run: n.Run, Verify: n.Verify,
		})
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding upgrade notes: %w", err)
	}
	fmt.Println(string(data))
	return nil
}

// buildPage loads the notes in dir and returns the upgrade page and the
// number of notes on it. When a note departs from the form it prints the
// problems and returns an error.
func buildPage(dir string) ([]byte, int, error) {
	fsys, notes, err := loadNotes(dir)
	if err != nil {
		return nil, 0, err
	}
	if problems := upgradenotes.Check(notes, upgradenotes.CheckOptions{}); len(problems) > 0 {
		printProblems(dir, problems)
		return nil, 0, fmt.Errorf("%s in %s; fix them before ralph notes generate",
			countOf(len(problems), "problem", "problems"), dir)
	}
	parts, err := upgradenotes.ReadParts(fsys)
	if err != nil {
		return nil, 0, err
	}
	return []byte(upgradenotes.Page(notes, parts)), len(notes), nil
}

// filledNote is a note file Fill changed, with its new bytes.
type filledNote struct {
	path string
	data []byte
}

// noteFiles returns the path of each note file at the top level of dir: the
// files Load reads.
func noteFiles(dir string) ([]string, error) {
	if _, err := notesFolder(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading upgrade notes folder: %w", err)
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".yaml" {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths, nil
}

// fillNotes runs Fill on every file in paths and returns the files it
// changed. It tries every file first, so the error names each file Fill
// refused, and the caller then writes none.
func fillNotes(paths []string, component, release string) ([]filledNote, error) {
	var (
		filled []filledNote
		errs   []error
	)
	for _, path := range paths {
		note, changed, err := fillNote(path, component, release)
		switch {
		case err != nil:
			errs = append(errs, err)
		case changed:
			filled = append(filled, note)
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("no note file was written:\n%w", errors.Join(errs...))
	}
	return filled, nil
}

func fillNote(path, component, release string) (filledNote, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return filledNote{}, false, fmt.Errorf("reading %s: %w", path, err)
	}
	out, changed, err := upgradenotes.Fill(data, component, release)
	if err != nil {
		return filledNote{}, false, fmt.Errorf("%s: %w", path, err)
	}
	return filledNote{path: path, data: out}, changed, nil
}

// writeFilled writes each filled note back and prints its path. A dry run
// prints the paths and writes nothing.
func writeFilled(filled []filledNote) error {
	for _, f := range filled {
		if dryRun {
			fmt.Printf("Would fill %s\n", f.path)
			continue
		}
		if err := os.WriteFile(f.path, f.data, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", f.path, err)
		}
		fmt.Printf("Filled %s\n", f.path)
	}
	return nil
}

func printFillSummary(filled, total int, component string) {
	item := component + " unreleased"
	files := countOf(total, "note file", "note files")
	switch {
	case filled == 0:
		fmt.Printf("No note file in %s says %s.\n", notesDir, item)
	case dryRun:
		fmt.Printf("Would fill %s in %d of %s.\n", item, filled, files)
	default:
		fmt.Printf("Filled %s in %d of %s.\n", item, filled, files)
	}
}

func init() {
	rootCmd.AddCommand(notesCmd)
	notesCmd.AddCommand(notesCheckCmd, notesShowCmd, notesGenerateCmd, notesFillCmd)
	notesCmd.PersistentFlags().StringVar(&notesDir, "dir", upgradenotes.DefaultDir,
		"Folder that holds the note files, _header.md and _legacy.md")

	notesCheckCmd.Flags().StringSliceVar(&notesComponents, "components", nil,
		"Component names that can be released (comma-separated); empty accepts any")

	notesShowCmd.Flags().StringVar(&notesSource, "source", "",
		"Read the notes of this configured recipe source instead of --dir")
	notesShowCmd.Flags().StringVar(&notesComponent, "component", "",
		"List only the notes of this component")
	notesShowCmd.Flags().StringVar(&notesFrom, "from", "",
		"With --component, list notes released after this version")
	notesShowCmd.Flags().StringVar(&notesTo, "to", "",
		"With --component, list notes released up to this version")
	supportJSONOutput(notesShowCmd)

	notesGenerateCmd.Flags().StringVar(&notesOut, "out", defaultUpgradePage,
		"File to write the upgrade page to")
	notesGenerateCmd.Flags().BoolVar(&notesCheckPage, "check", false,
		"Write nothing; exit 1 when the page on disk differs from the generated one")
}
