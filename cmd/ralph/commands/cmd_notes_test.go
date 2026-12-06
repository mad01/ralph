package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mad01/ralph/upgradenotes"
)

// notesTestdata is the upgradenotes test folder, relative to this package:
// six real notes, _header.md, _legacy.md and the golden page they give.
const notesTestdata = "../../../upgradenotes/testdata"

// copyNotes copies the six real notes, _header.md and _legacy.md from the
// upgradenotes testdata into dir, which it creates.
func copyNotes(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(notesTestdata)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if filepath.Ext(name) != ".yaml" && name != upgradenotes.HeaderFile &&
			name != upgradenotes.LegacyFile {
			continue
		}
		writeTestFile(
			t,
			filepath.Join(dir, name),
			readTestFile(t, filepath.Join(notesTestdata, name)),
		)
	}
}

// seedNotes returns a fresh notes folder holding the testdata notes.
func seedNotes(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "upgrade-notes")
	copyNotes(t, dir)
	return dir
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// editTestFile replaces old with replacement in the file at path, and fails
// when old is not there.
func editTestFile(t *testing.T, path, old, replacement string) {
	t.Helper()
	body := readTestFile(t, path)
	if !strings.Contains(body, old) {
		t.Fatalf("%s does not hold %q", path, old)
	}
	writeTestFile(t, path, strings.Replace(body, old, replacement, 1))
}

// dropVerify cuts the verify field, the last field of every testdata note,
// from the note at path.
func dropVerify(t *testing.T, path string) {
	t.Helper()
	body := readTestFile(t, path)
	i := strings.Index(body, "\nverify:")
	if i < 0 {
		t.Fatalf("%s has no verify field", path)
	}
	writeTestFile(t, path, body[:i+1])
}

func TestNotesCheck_CleanFolder(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)

	res := runRalph(t, "notes", "check", "--dir", dir)
	if res.err != nil {
		t.Fatalf("notes check: %v\n%s", res.err, res.stdout)
	}
	if want := "6 upgrade notes in " + dir + ", no problems.\n"; res.stdout != want {
		t.Errorf("stdout = %q, want %q", res.stdout, want)
	}
}

// Without --dir, check reads docs/upgrade-notes under the working directory.
func TestNotesCheck_DefaultDir(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	copyNotes(t, filepath.Join(root, "docs", "upgrade-notes"))
	t.Chdir(root)

	res := runRalph(t, "notes", "check")
	if res.err != nil || !strings.HasPrefix(res.stdout, "6 upgrade notes in docs/upgrade-notes") {
		t.Errorf("notes check: err=%v stdout=%q", res.err, res.stdout)
	}
}

func TestNotesCheck_MissingFieldNamesFile(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	path := filepath.Join(dir, "harvest-new-tool.yaml")
	dropVerify(t, path)

	res := runRalph(t, "notes", "check", "--dir", dir)
	if res.err == nil {
		t.Fatalf("notes check passed a note with no verify:\n%s", res.stdout)
	}
	if want := path + ": verify is missing or empty\n"; res.stdout != want {
		t.Errorf("stdout = %q, want %q", res.stdout, want)
	}
	if !strings.Contains(res.err.Error(), "1 problem in "+dir) {
		t.Errorf("err = %v, want it to count 1 problem", res.err)
	}
}

func TestNotesCheck_ParseErrorNamesFile(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	writeTestFile(t, filepath.Join(dir, "broken.yaml"), "id: broken\nowner: someone\n")

	res := runRalph(t, "notes", "check", "--dir", dir)
	if res.err == nil || !strings.Contains(res.err.Error(), "broken.yaml") {
		t.Errorf("notes check: err = %v, want it to name broken.yaml", res.err)
	}
}

func TestNotesCheck_Components(t *testing.T) {
	tests := []struct {
		name       string
		components string
		wantErr    bool
	}{
		{name: "every since component listed", components: "belt,harvest,ralph"},
		{name: "ralph left out", components: "belt,harvest", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateHome(t)
			dir := seedNotes(t)

			res := runRalph(t, "notes", "check", "--dir", dir, "--components", tt.components)
			if (res.err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v\n%s", res.err, tt.wantErr, res.stdout)
			}
			want := filepath.Join(dir, "ralph-state-files-follow-config.yaml") +
				`: since item "ralph 0.4.0" names component "ralph"`
			if strings.Contains(res.stdout, want) != tt.wantErr {
				t.Errorf(
					"stdout = %q, want the ralph problem only when ralph is left out",
					res.stdout,
				)
			}
		})
	}
}

// headingOrder fails the test unless every heading is in out, in the order
// given.
func headingOrder(t *testing.T, out string, headings ...string) {
	t.Helper()
	last := -1
	for _, h := range headings {
		i := strings.Index(out, "\n"+h+"\n")
		if i <= last {
			t.Fatalf("heading %q missing or out of order in:\n%s", h, out)
		}
		last = i
	}
}

func TestNotesShow_AllNotesNewestFirst(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)

	res := runRalph(t, "notes", "show", "--dir", dir)
	if res.err != nil {
		t.Fatalf("notes show: %v", res.err)
	}
	if first, _, _ := strings.Cut(res.stdout, "\n"); first != "6 upgrade notes in "+dir+":" {
		t.Errorf("first line = %q", first)
	}
	headingOrder(t, res.stdout,
		"2026-11-24 brain, ask: the service and the ask skill are removed",
		"2026-11-23 harvest: the tool and its skill are removed",
		"2026-11-20 belt: the main-checkout guard keeps main checkouts read-only",
		"2026-11-15 harvest: a new tool saves session knowledge to the brain inbox",
		"2026-11-14 srtspec, speak: the srt-run launcher path moves to the srtspec recipe",
		"2026-11-13 ralph: State files follow the config file",
	)
	if !strings.Contains(res.stdout, "  Run:\n    `ralph up`. It points") {
		t.Errorf("the srtspec run is not under its label, ready to copy:\n%s", res.stdout)
	}
}

func TestNotesShow_ComponentRange(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	const (
		ralphState   = "2026-11-13 ralph: State files follow the config file"
		harvestGone  = "2026-11-23 harvest: the tool and its skill are removed"
		harvestAdded = "2026-11-15 harvest: a new tool saves session knowledge to the brain inbox"
	)
	tests := []struct {
		name      string
		args      []string
		wantFirst string
		headings  []string
	}{
		{
			name:      "ralph release in range",
			args:      []string{"--component", "ralph", "--from", "0.3.0", "--to", "0.4.0"},
			wantFirst: "1 upgrade note for ralph after 0.3.0 up to 0.4.0 in " + dir + ":",
			headings:  []string{ralphState},
		},
		{
			name:      "ralph release after the range",
			args:      []string{"--component", "ralph", "--to", "v0.3.9"},
			wantFirst: "No upgrade notes for ralph up to v0.3.9 in " + dir + ".",
		},
		{
			name:      "harvest up to main",
			args:      []string{"--component", "harvest"},
			wantFirst: "2 upgrade notes for harvest in " + dir + ":",
			headings:  []string{harvestGone, harvestAdded},
		},
		{
			name:      "harvest has no release yet",
			args:      []string{"--component", "harvest", "--to", "1.0.0"},
			wantFirst: "No upgrade notes for harvest up to 1.0.0 in " + dir + ".",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runRalph(t, append([]string{"notes", "show", "--dir", dir}, tt.args...)...)
			if res.err != nil {
				t.Fatalf("notes show: %v", res.err)
			}
			if first, _, _ := strings.Cut(res.stdout, "\n"); first != tt.wantFirst {
				t.Errorf("first line = %q, want %q", first, tt.wantFirst)
			}
			headingOrder(t, res.stdout, tt.headings...)
			if got := strings.Count(res.stdout, "  Change:\n"); got != len(tt.headings) {
				t.Errorf("listed %d notes, want %d:\n%s", got, len(tt.headings), res.stdout)
			}
		})
	}
}

func TestNotesShow_UsageErrors(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--from", "1.0.0"}, "--from and --to need --component"},
		{[]string{"--to", "1.0.0"}, "--from and --to need --component"},
		{[]string{"--source", "moon", "--dir", dir}, "--dir and --source cannot be used together"},
		{[]string{"--component", "belt", "--to", "next"}, "not a version"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			args := append([]string{"notes", "show"}, tt.args...)
			if !slices.Contains(tt.args, "--dir") {
				args = append(args, "--dir", dir)
			}
			res := runRalph(t, args...)
			if res.err == nil || !strings.Contains(res.err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", res.err, tt.want)
			}
			if res.stdout != "" {
				t.Errorf("stdout = %q, want nothing on a usage error", res.stdout)
			}
		})
	}
}

func TestNotesShow_OutputJSON(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)

	res := runRalph(t, "notes", "show", "--dir", dir, "--component", "harvest", "-o", "json")
	if res.err != nil {
		t.Fatalf("notes show -o json: %v", res.err)
	}
	var doc struct {
		Notes []map[string]any `json:"notes"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &doc); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\n%s", err, res.stdout)
	}
	var ids []string
	for _, n := range doc.Notes {
		ids = append(ids, n["id"].(string))
	}
	if want := []string{"harvest-removed", "harvest-new-tool"}; !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
	keys := []string{"id", "date", "components", "since", "title", "change", "run", "verify"}
	for _, k := range keys {
		if _, ok := doc.Notes[1][k]; !ok {
			t.Errorf("note has no %q key: %v", k, doc.Notes[1])
		}
	}
	if len(doc.Notes[1]) != len(keys) {
		t.Errorf("note has keys %v, want exactly %v", doc.Notes[1], keys)
	}
}

// --source reads the notes folder in a recipe source's checkout under the
// state dir, from a read-only config load: nothing is cloned or fetched.
func TestNotesShow_Source(t *testing.T) {
	home := isolateHome(t)
	dotfiles := filepath.Join(home, "dotfiles")
	if err := os.MkdirAll(dotfiles, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, `dotfiles_repo_path = "`+dotfiles+`"
`+recipeSource("moon")+recipeSource("bare")+recipeSource("far"))
	sources := filepath.Join(home, ".config", "ralph", "sources")
	copyNotes(t, filepath.Join(sources, "moon", "docs", "upgrade-notes"))
	if err := os.MkdirAll(filepath.Join(sources, "bare"), 0o755); err != nil {
		t.Fatal(err)
	}

	res := runRalph(t, "notes", "show", "--source", "moon", "--component", "belt")
	if res.err != nil {
		t.Fatalf("notes show --source moon: %v\n%s", res.err, res.stderr)
	}
	if first, _, _ := strings.Cut(res.stdout, "\n"); first != "1 upgrade note for belt in recipe source moon:" {
		t.Errorf("first line = %q", first)
	}
	headingOrder(t, res.stdout,
		"2026-11-20 belt: the main-checkout guard keeps main checkouts read-only")
	if _, err := os.Stat(filepath.Join(sources, "far")); !os.IsNotExist(err) {
		t.Errorf("notes show created a checkout for far (stat err %v)", err)
	}

	for source, want := range map[string]string{
		"nope": `no recipe source named "nope" in the config (configured: moon, bare, far)`,
		"bare": `recipe source "bare" has no upgrade notes folder at`,
		"far":  `recipe source "far" is not cloned at`,
	} {
		res := runRalph(t, "notes", "show", "--source", source)
		if res.err == nil || !strings.Contains(res.err.Error(), want) {
			t.Errorf("--source %s: err = %v, want it to contain %q", source, res.err, want)
		}
	}
}

// recipeSource returns a [[recipe_sources]] entry for name. The URL is never
// fetched: show loads the config read-only.
func recipeSource(name string) string {
	return "\n[[recipe_sources]]\nname = \"" + name + "\"\nurl = \"https://example.com/" + name + ".git\"\n"
}

func TestNotesGenerate_WritesAndChecksPage(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	out := filepath.Join(t.TempDir(), "UPGRADING.md")
	golden := readTestFile(t, filepath.Join(notesTestdata, "page.golden"))

	if res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out); res.err != nil {
		t.Fatalf("notes generate: %v", res.err)
	}
	if got := readTestFile(t, out); got != golden {
		t.Errorf("generated page differs from page.golden:\n%s", got)
	}
	if res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out, "--check"); res.err != nil {
		t.Errorf("--check right after generate: %v", res.err)
	}

	editTestFile(t, filepath.Join(dir, "srtspec-srt-run-moves.yaml"),
		"title: the srt-run", "title: the new srt-run")
	res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out, "--check")
	if res.err == nil || !strings.Contains(res.err.Error(), out+" differs") {
		t.Errorf("--check after an edit: err = %v, want it to say %s differs", res.err, out)
	}
	if got := readTestFile(t, out); got != golden {
		t.Error("--check wrote the page")
	}
}

// The --check failure agrees in number with the notes, says the page is
// rebuilt at release, and does not tell a pull request author to run
// generate.
func TestNotesGenerate_CheckMessage(t *testing.T) {
	for _, tt := range []struct {
		name string
		ids  []string
		want string // with the notes folder for %s
	}{
		{"one note", []string{"harvest-removed"}, "the 1 upgrade note in %s gives;"},
		{
			"two notes",
			[]string{"harvest-removed", "brain-ask-removed"},
			"the 2 upgrade notes in %s give;",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateHome(t)
			dir := t.TempDir()
			for _, id := range tt.ids {
				name := id + ".yaml"
				writeTestFile(t, filepath.Join(dir, name),
					readTestFile(t, filepath.Join(notesTestdata, name)))
			}
			out := filepath.Join(t.TempDir(), "UPGRADING.md")
			writeTestFile(t, out, "stale\n")

			res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out, "--check")

			if res.err == nil {
				t.Fatal("--check on a stale page: no error")
			}
			msg := res.err.Error()
			if want := fmt.Sprintf(tt.want, dir); !strings.Contains(msg, want) ||
				!strings.Contains(msg, "the page is rebuilt at release") {
				t.Errorf("error %q, want it to hold %q and say the page is rebuilt at release",
					msg, want)
			}
			if strings.Contains(msg, "run ralph notes generate") {
				t.Errorf("error %q tells the reader to run generate", msg)
			}
		})
	}
}

func TestNotesGenerate_RefusesOnProblem(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	path := filepath.Join(dir, "belt-main-checkout-guard.yaml")
	dropVerify(t, path)
	out := filepath.Join(t.TempDir(), "UPGRADING.md")

	res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out)
	if res.err == nil || !strings.Contains(res.err.Error(), "1 problem in "+dir) {
		t.Errorf("err = %v, want it to count 1 problem", res.err)
	}
	if !strings.Contains(res.stdout, path+": verify is missing or empty") {
		t.Errorf("stdout does not name the problem:\n%s", res.stdout)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("generate wrote %s despite a problem (stat err %v)", out, err)
	}
}

func TestNotesGenerate_DryRunWritesNothing(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	out := filepath.Join(t.TempDir(), "UPGRADING.md")

	res := runRalph(t, "notes", "generate", "--dir", dir, "--out", out, "--dry-run")
	if res.err != nil || !strings.HasPrefix(res.stdout, "Would write "+out) {
		t.Errorf("generate --dry-run: err=%v stdout=%q", res.err, res.stdout)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("generate --dry-run wrote %s (stat err %v)", out, err)
	}
}

// oldTime is the modification time ageNotes gives every note file, so a test
// can tell a file that was written back from one that was not.
var oldTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

// ageNotes sets every note file in dir to oldTime and returns their bytes by
// name.
func ageNotes(t *testing.T, dir string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string, len(paths))
	for _, path := range paths {
		files[filepath.Base(path)] = readTestFile(t, path)
		if err := os.Chtimes(path, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// checkUntouched fails the test for each file in before, except skip, whose
// bytes or modification time changed.
func checkUntouched(t *testing.T, dir string, before map[string]string, skip string) {
	t.Helper()
	for name, body := range before {
		if name == skip {
			continue
		}
		path := filepath.Join(dir, name)
		if readTestFile(t, path) != body {
			t.Errorf("%s changed", name)
		}
		if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(oldTime) {
			t.Errorf("%s was written back (stat err %v)", name, err)
		}
	}
}

func TestNotesFill(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	belt := "belt-main-checkout-guard.yaml"
	before := ageNotes(t, dir)

	res := runRalph(t, "notes", "fill", "belt", "2.29.0", "--dir", dir)
	if res.err != nil {
		t.Fatalf("notes fill: %v", res.err)
	}
	beltPath := filepath.Join(dir, belt)
	want := "Filled " + beltPath + "\nFilled belt unreleased in 1 of 6 note files.\n"
	if res.stdout != want {
		t.Errorf("stdout = %q, want %q", res.stdout, want)
	}
	wantBelt := strings.Replace(before[belt], "since: [belt unreleased]", "since: [belt 2.29.0]", 1)
	if got := readTestFile(t, beltPath); got != wantBelt {
		t.Errorf("%s =\n%s\nwant\n%s", belt, got, wantBelt)
	}
	checkUntouched(t, dir, before, belt)

	before = ageNotes(t, dir)
	res = runRalph(t, "notes", "fill", "belt", "2.29.0", "--dir", dir)
	if want := "No note file in " + dir + " says belt unreleased.\n"; res.err != nil ||
		res.stdout != want {
		t.Errorf("second fill: err=%v stdout=%q, want %q", res.err, res.stdout, want)
	}
	checkUntouched(t, dir, before, "")
}

func TestNotesFill_RefusedFileWritesNothing(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	escaped := filepath.Join(dir, "escaped.yaml")
	writeTestFile(t, escaped, "id: escaped\nsince: [\"belt\\x20unreleased\"]\n")
	before := ageNotes(t, dir)

	res := runRalph(t, "notes", "fill", "belt", "2.29.0", "--dir", dir)
	if res.err == nil || !strings.Contains(res.err.Error(), escaped+": ") ||
		!strings.Contains(res.err.Error(), "no note file was written") {
		t.Errorf("err = %v, want it to name %s and say no file was written", res.err, escaped)
	}
	if res.stdout != "" {
		t.Errorf("stdout = %q, want nothing", res.stdout)
	}
	checkUntouched(t, dir, before, "")
}

// A note file that is a symlink is not filled, so fill never writes through it
// to a file outside --dir.
func TestNotesFill_SkipsASymlink(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	target := filepath.Join(t.TempDir(), "outside.yaml")
	body := readTestFile(t, filepath.Join(dir, "belt-main-checkout-guard.yaml"))
	body = strings.Replace(body, "id: belt-main-checkout-guard", "id: linked", 1)
	writeTestFile(t, target, body)
	if err := os.Symlink(target, filepath.Join(dir, "linked.yaml")); err != nil {
		t.Fatal(err)
	}

	res := runRalph(t, "notes", "fill", "belt", "2.29.0", "--dir", dir)

	if res.err != nil {
		t.Fatalf("notes fill: %v", res.err)
	}
	if got := readTestFile(t, target); got != body {
		t.Errorf("fill wrote through the symlink; %s is now:\n%s", target, got)
	}
	if strings.Contains(res.stdout, "linked.yaml") {
		t.Errorf("stdout names the symlink:\n%s", res.stdout)
	}
}

func TestNotesFill_BadArguments(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	before := ageNotes(t, dir)
	for _, args := range [][]string{{"belt", "next"}, {"", "1.0.0"}} {
		res := runRalph(t, append([]string{"notes", "fill", "--dir", dir}, args...)...)
		if res.err == nil {
			t.Errorf("fill %q: no error", args)
		}
	}
	checkUntouched(t, dir, before, "")
}

func TestNotesFill_DryRunWritesNothing(t *testing.T) {
	isolateHome(t)
	dir := seedNotes(t)
	before := ageNotes(t, dir)

	res := runRalph(t, "notes", "fill", "belt", "v2.29.0", "--dir", dir, "--dry-run")
	want := "Would fill " + filepath.Join(dir, "belt-main-checkout-guard.yaml") +
		"\nWould fill belt unreleased in 1 of 6 note files.\n"
	if res.err != nil || res.stdout != want {
		t.Errorf("fill --dry-run: err=%v stdout=%q, want %q", res.err, res.stdout, want)
	}
	checkUntouched(t, dir, before, "")
}

// TestNotesShow_LoadErrorIsPrintable checks that a load error does not carry
// control characters from a note file to the terminal.
func TestNotesShow_LoadErrorIsPrintable(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	note := "\"x\\e]52;c;SGVsbG8=\\a\": 1\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}

	res := runRalph(t, "notes", "show", "--dir", dir)
	if res.err == nil {
		t.Fatal("notes show: want an error for a key Note does not know")
	}
	if msg := res.err.Error(); strings.ContainsAny(msg, "\x1b\x07") {
		t.Errorf("error holds control characters: %q", msg)
	} else if !strings.Contains(msg, "bad.yaml") {
		t.Errorf("error = %q, want it to name bad.yaml", msg)
	}
}
