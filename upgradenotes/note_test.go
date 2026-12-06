package upgradenotes_test

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mad01/ralph/upgradenotes"
)

// TestLoadTestdataHasNoProblems loads notes built from real entries: ralph's
// docs/UPGRADING.md entry for #69 and five thismoon entries in the checked
// form. Their change, run and verify text is kept as the entries wrote it.
func TestLoadTestdataHasNoProblems(t *testing.T) {
	notes, err := upgradenotes.Load(os.DirFS("testdata"))
	if err != nil {
		t.Fatalf("Load(testdata): %v", err)
	}
	if len(notes) != 6 {
		t.Fatalf("Load(testdata) returned %d notes, want 6", len(notes))
	}
	opts := []upgradenotes.CheckOptions{
		{},
		{Components: []string{"belt", "harvest", "ralph"}},
	}
	for _, o := range opts {
		for _, p := range upgradenotes.Check(notes, o) {
			t.Errorf("Check(testdata, %v): %s", o.Components, p)
		}
	}
}

func TestLoadReadsTopLevelYAMLInNameOrder(t *testing.T) {
	fsys := fstest.MapFS{
		"b.yaml":      {Data: []byte(validNote("b"))},
		"a.yaml":      {Data: []byte(validNote("a"))},
		"README.md":   {Data: []byte("# Upgrade notes\n")},
		"old.yml":     {Data: []byte("not: a note\n")},
		"sub/c.yaml":  {Data: []byte(validNote("c"))},
		"dir.yaml/x":  {Data: []byte("x")},
		"plain.txt":   {Data: []byte("text")},
		"z.yaml.orig": {Data: []byte("x")},
	}
	notes, err := upgradenotes.Load(fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var files []string
	for _, n := range notes {
		files = append(files, n.File)
	}
	if want := []string{"a.yaml", "b.yaml"}; !slices.Equal(files, want) {
		t.Errorf("Load files = %v, want %v", files, want)
	}
}

func TestLoadJoinsOneErrorPerFailedFile(t *testing.T) {
	fsys := fstest.MapFS{
		"good.yaml":  {Data: []byte(validNote("good"))},
		"typo.yaml":  {Data: []byte(validNote("typo") + "veriify: x\n")},
		"empty.yaml": {Data: []byte("")},
	}
	notes, err := upgradenotes.Load(fsys)
	if err == nil {
		t.Fatal("Load: want an error, got nil")
	}
	if notes != nil {
		t.Errorf("Load returned %d notes with an error, want none", len(notes))
	}
	for _, name := range []string{"typo.yaml", "empty.yaml"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("Load error %q does not name %s", err, name)
		}
	}
	if !errors.Is(err, upgradenotes.ErrEmpty) {
		t.Errorf("Load error %q: want it to wrap ErrEmpty", err)
	}
}

// TestLoadLenientKeepsTheGoodNotes checks that a key from a newer note form
// is ignored, that a file that still fails is skipped with a problem that
// names it, and that the other notes load.
func TestLoadLenientKeepsTheGoodNotes(t *testing.T) {
	fsys := fstest.MapFS{
		"good.yaml":  {Data: []byte(validNote("good"))},
		"newer.yaml": {Data: []byte(validNote("newer") + "hosts: [a]\n")},
		"bad.yaml": {Data: []byte(strings.Replace(
			validNote("bad"), "title: main-checkout guard", "title: [a, b]", 1))},
		"empty.yaml": {Data: []byte("")},
		"other.yaml": {Data: []byte("foo: bar\n")},
		"README.md":  {Data: []byte("# notes\n")},
	}
	notes, skipped, err := upgradenotes.LoadLenient(fsys)
	if err != nil {
		t.Fatalf("LoadLenient: %v", err)
	}
	if want := []string{"good.yaml", "newer.yaml"}; !slices.Equal(files(notes), want) {
		t.Errorf("LoadLenient notes = %v, want %v", files(notes), want)
	}
	var skippedFiles []string
	for _, p := range skipped {
		skippedFiles = append(skippedFiles, p.File)
		if p.Message == "" || strings.Contains(p.Message, p.File) ||
			strings.HasPrefix(p.Message, "upgradenotes:") {
			t.Errorf("problem %q: want a reason that does not repeat the file name", p)
		}
	}
	if want := []string{"bad.yaml", "empty.yaml", "other.yaml"}; !slices.Equal(skippedFiles, want) {
		t.Errorf("LoadLenient skipped %v, want %v", skippedFiles, want)
	}
}

// closedFS is an fs.FS that cannot be opened, so its folder cannot be listed.
type closedFS struct{}

func (closedFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func TestLoadLenientUnreadableFolder(t *testing.T) {
	notes, skipped, err := upgradenotes.LoadLenient(closedFS{})
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("LoadLenient error = %v, want it to wrap fs.ErrPermission", err)
	}
	if notes != nil || skipped != nil {
		t.Errorf("LoadLenient = %v, %v with an error, want no notes and no problems",
			notes, skipped)
	}
}

func TestIsNoteFile(t *testing.T) {
	for name, want := range map[string]bool{
		"a.yaml": true, "_header.md": false, "a.yml": false, "a.yaml.orig": false, "yaml": false,
	} {
		if got := upgradenotes.IsNoteFile(name); got != want {
			t.Errorf("IsNoteFile(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestParseDecodesANote(t *testing.T) {
	n, err := upgradenotes.Parse("belt-guard.yaml", []byte(validNote("belt-guard")))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := upgradenotes.Note{
		ID:         "belt-guard",
		Date:       "2026-11-20",
		Components: []string{"belt"},
		Since:      []string{"belt unreleased"},
		Title:      "main-checkout guard",
		Change:     "belt now refuses an edit in a main checkout (#511).",
		Run:        "ralph up\n",
		Verify:     "belt doctor\n",
		File:       "belt-guard.yaml",
	}
	if !reflect.DeepEqual(n, want) {
		t.Errorf("Parse = %+v\nwant    %+v", n, want)
	}
}

func TestParseReadsDateAsText(t *testing.T) {
	for _, line := range []string{"date: 2026-11-24", `date: "2026-11-24"`, "date: '2026-11-24'"} {
		data := strings.Replace(validNote("x"), "date: 2026-11-20", line, 1)
		n, err := upgradenotes.Parse("x.yaml", []byte(data))
		if err != nil {
			t.Errorf("Parse with %q: %v", line, err)
			continue
		}
		if n.Date != "2026-11-24" {
			t.Errorf("Parse with %q: Date = %q, want 2026-11-24", line, n.Date)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		wantText string // the error names this
		wantErr  error  // and wraps this, when set
	}{
		{"unknown key", validNote("x") + "veriify: belt doctor\n", "veriify", nil},
		{
			"second document",
			validNote("x") + "---\n" + validNote("y"),
			"",
			upgradenotes.ErrSecondDocument,
		},
		{
			"empty second document",
			validNote("x") + "---\nid: y\n",
			"",
			upgradenotes.ErrSecondDocument,
		},
		{"empty file", "", "", upgradenotes.ErrEmpty},
		{"comments only", "# a note\n", "", upgradenotes.ErrEmpty},
		{
			"list for a text field",
			strings.Replace(validNote("x"), "title: main-checkout guard", "title: [a, b]", 1),
			"line 5",
			nil,
		},
		{
			"text for a list field",
			strings.Replace(validNote("x"), "components: [belt]", "components: {a: b}", 1),
			"line 3",
			nil,
		},
		{"not YAML", "id: [x\n", "", nil},
		{"null second document", validNote("x") + "---\n~\n", "", upgradenotes.ErrSecondDocument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := upgradenotes.Parse("x.yaml", []byte(tt.data))
			if err == nil {
				t.Fatal("Parse: want an error, got nil")
			}
			if !strings.Contains(err.Error(), "x.yaml") {
				t.Errorf("Parse error %q does not name the file", err)
			}
			if tt.wantText != "" && !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("Parse error %q does not name %q", err, tt.wantText)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("Parse error %q: want it to wrap %v", err, tt.wantErr)
			}
		})
	}
}

// TestParseAcceptsTrailingEmptyDocuments checks that a "---" with nothing
// after it, or with a comment only, still parses as the one note.
func TestParseAcceptsTrailingEmptyDocuments(t *testing.T) {
	for _, tail := range []string{"---\n", "---\n# end\n", "---\n---\n", "...\n"} {
		n, err := upgradenotes.Parse("x.yaml", []byte(validNote("x")+tail))
		if err != nil {
			t.Errorf("Parse with tail %q: %v", tail, err)
			continue
		}
		if n.ID != "x" {
			t.Errorf("Parse with tail %q: ID = %q, want x", tail, n.ID)
		}
	}
}

// TestParseSecondDocumentSyntaxError checks that bad YAML after a separator
// is reported as that error, with the file name, and not as a second note.
func TestParseSecondDocumentSyntaxError(t *testing.T) {
	_, err := upgradenotes.Parse("x.yaml", []byte(validNote("x")+"---\n: : bad ["))
	if err == nil {
		t.Fatal("Parse: want an error, got nil")
	}
	if errors.Is(err, upgradenotes.ErrSecondDocument) {
		t.Errorf("Parse error %q wraps ErrSecondDocument; want the syntax error", err)
	}
	for _, want := range []string{"x.yaml", "did not find expected key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Parse error %q does not name %q", err, want)
		}
	}
}

// validNote returns the note form from the ticket, with the given id.
func validNote(id string) string {
	return "id: " + id + `
date: 2026-11-20
components: [belt]
since: [belt unreleased]
title: main-checkout guard
change: belt now refuses an edit in a main checkout (#511).
run: |
  ralph up
verify: |
  belt doctor
`
}
