package upgradenotes_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mad01/ralph/upgradenotes"
)

// update rewrites the golden files in testdata from what the code renders
// now: go test ./upgradenotes/ -update. Read the diff before you commit it.
// testdata/thismoon-entries.md is a copy of a real page, not a golden file,
// so -update leaves it alone.
var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// TestPageGolden renders testdata the way the generate command reads a notes
// folder: the six notes, _header.md and _legacy.md.
func TestPageGolden(t *testing.T) {
	parts, err := upgradenotes.ReadParts(os.DirFS("testdata"))
	if err != nil {
		t.Fatalf("ReadParts(testdata): %v", err)
	}
	checkGolden(t, "page.golden", upgradenotes.Page(loadTestdata(t), parts))
}

// TestPageKeepsThismoonEntries renders the five notes converted from
// thismoon's docs/UPGRADING.md and compares them with lines 21-83 of that
// page, copied to testdata/thismoon-entries.md.
func TestPageKeepsThismoonEntries(t *testing.T) {
	notes := slices.DeleteFunc(loadTestdata(t), func(n upgradenotes.Note) bool {
		return n.ID == "ralph-state-files-follow-config"
	})
	if len(notes) != 5 {
		t.Fatalf("got %d thismoon notes, want 5", len(notes))
	}
	page := upgradenotes.Page(notes, upgradenotes.Parts{})
	got := strings.TrimPrefix(page, upgradenotes.PageMarker+"\n\n")
	want := string(readTestdata(t, "thismoon-entries.md"))
	if got != want {
		t.Errorf("rendered entries differ from thismoon's page: %s", firstDiff(got, want))
	}
}

func TestPageParts(t *testing.T) {
	// The legacy text holds bytes a rewrite would touch: trailing spaces, a
	// tab, a comment and a heading level the notes do not use.
	legacy := "## 2020-01-01 old: frozen entry  \n\n\tindented\n<!-- kept -->\n### odd\n"
	page := upgradenotes.Page(
		[]upgradenotes.Note{note("a", "2026-12-01")},
		upgradenotes.Parts{Header: "# Upgrading\n\nIntro.\n", Legacy: legacy + "\n\n"},
	)

	if first, _, _ := strings.Cut(page, "\n"); first != upgradenotes.PageMarker {
		t.Errorf("first line = %q, want the marker", first)
	}
	header := strings.Index(page, "# Upgrading")
	entry := strings.Index(page, "## 2026-12-01")
	old := strings.Index(page, legacy)
	if header < 0 || entry < 0 || old < 0 || header >= entry || entry >= old {
		t.Errorf("want header, notes, legacy in order; got offsets %d, %d, %d in:\n%s",
			header, entry, old, page)
	}
	if !strings.HasSuffix(page, "\n\n"+legacy) || strings.HasSuffix(page, "\n\n\n") {
		t.Errorf("page should end with the legacy text and one newline; got tail %q",
			page[max(0, len(page)-40):])
	}
}

func TestPageEmptyParts(t *testing.T) {
	notes := []upgradenotes.Note{note("a", "2026-12-01")}
	entryA := strings.TrimSuffix(
		strings.TrimPrefix(upgradenotes.Page(notes, upgradenotes.Parts{}),
			upgradenotes.PageMarker+"\n\n"), "\n")
	m := upgradenotes.PageMarker

	tests := []struct {
		name  string
		notes []upgradenotes.Note
		parts upgradenotes.Parts
		want  string
	}{
		{"nothing", nil, upgradenotes.Parts{}, m + "\n"},
		{"header only", nil, upgradenotes.Parts{Header: "# Up\n"}, m + "\n\n# Up\n"},
		{"legacy only", nil, upgradenotes.Parts{Legacy: "old\n"}, m + "\n\nold\n"},
		{
			"no notes", nil,
			upgradenotes.Parts{Header: "# Up", Legacy: "old"},
			m + "\n\n# Up\n\nold\n",
		},
		{
			"empty legacy", notes,
			upgradenotes.Parts{Header: "# Up\n"},
			m + "\n\n# Up\n\n" + entryA + "\n",
		},
		{
			"empty header", notes,
			upgradenotes.Parts{Legacy: "old\n"},
			m + "\n\n" + entryA + "\n\nold\n",
		},
		{
			"blank parts", notes,
			upgradenotes.Parts{Header: " \n\n", Legacy: "\n"},
			m + "\n\n" + entryA + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := upgradenotes.Page(tt.notes, tt.parts); got != tt.want {
				t.Errorf("Page() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestPageEntryForm pins the entry form for a note with two components, two
// since items and text that ends in a newline, as a YAML block scalar does.
func TestPageEntryForm(t *testing.T) {
	n := upgradenotes.Note{
		ID:         "two-parts",
		Date:       "2026-12-01",
		Components: []string{"ralph", "belt"},
		Since:      []string{"ralph 0.5.0", "belt unreleased"},
		Title:      "a title",
		Change:     "#1. What changed.\n",
		Run:        "`ralph up`.\n",
		Verify:     "`ralph version` prints it.\n",
	}
	want := upgradenotes.PageMarker + "\n\n" +
		"## 2026-12-01 ralph, belt: a title\n\n" +
		"Change: #1. What changed.\n\n" +
		"Run: `ralph up`.\n\n" +
		"Verify: `ralph version` prints it.\n\n" +
		"Since: ralph 0.5.0, belt unreleased.\n"
	if got := upgradenotes.Page([]upgradenotes.Note{n}, upgradenotes.Parts{}); got != want {
		t.Errorf("Page() = %q, want %q", got, want)
	}
}

// TestPageRunOpensWithBlock checks that a run that opens with a list or a
// code fence goes below its label, and prose with a list after it stays on
// the label line.
func TestPageRunOpensWithBlock(t *testing.T) {
	tests := []struct {
		name, run, want string
	}{
		{
			"numbered list",
			"1. `ralph up`\n2. `belt doctor`\n",
			"Run:\n\n1. `ralph up`\n2. `belt doctor`",
		},
		{"dash list", "- one\n- two\n", "Run:\n\n- one\n- two"},
		{"code fence", "```sh\nralph up\n```\n", "Run:\n\n```sh\nralph up\n```"},
		{"prose then list", "in order:\n\n1. one\n", "Run: in order:\n\n1. one"},
		{"number in prose", "2026 is the year.\n", "Run: 2026 is the year."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := note("a", "2026-12-01")
			n.Run = tt.run
			page := upgradenotes.Page([]upgradenotes.Note{n}, upgradenotes.Parts{})
			if !strings.Contains(page, "\n\n"+tt.want+"\n\nVerify: ") {
				t.Errorf("page lacks %q:\n%s", tt.want, page)
			}
		})
	}
}

func TestPageOrder(t *testing.T) {
	notes := []upgradenotes.Note{
		note("old", "2026-11-01"),
		note("same-b", "2026-11-20"),
		note("new", "2026-12-01"),
		note("same-a", "2026-11-20"),
	}
	given := ids(notes)
	page := upgradenotes.Page(notes, upgradenotes.Parts{})

	want := []string{"new", "same-a", "same-b", "old"}
	if got := headingIDs(page); !slices.Equal(got, want) {
		t.Errorf("headings in order %v, want %v", got, want)
	}
	if !slices.Equal(ids(notes), given) {
		t.Errorf("Page reordered the caller's slice: %v, want %v", ids(notes), given)
	}
	slices.Reverse(notes)
	if again := upgradenotes.Page(notes, upgradenotes.Parts{}); again != page {
		t.Errorf("the same notes in another order give another page:\n%s\nwant:\n%s", again, page)
	}
}

func TestReadParts(t *testing.T) {
	header := &fstest.MapFile{Data: []byte("# Upgrading\n")}
	legacy := &fstest.MapFile{Data: []byte("## old\n")}
	tests := []struct {
		name string
		fsys fstest.MapFS
		want upgradenotes.Parts
	}{
		{
			"both",
			fstest.MapFS{"_header.md": header, "_legacy.md": legacy},
			upgradenotes.Parts{Header: "# Upgrading\n", Legacy: "## old\n"},
		},
		{
			"header only",
			fstest.MapFS{"_header.md": header},
			upgradenotes.Parts{Header: "# Upgrading\n"},
		},
		{"legacy only", fstest.MapFS{"_legacy.md": legacy}, upgradenotes.Parts{Legacy: "## old\n"}},
		{"neither", fstest.MapFS{"a.yaml": &fstest.MapFile{}}, upgradenotes.Parts{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upgradenotes.ReadParts(tt.fsys)
			if err != nil {
				t.Fatalf("ReadParts: %v", err)
			}
			if got != tt.want {
				t.Errorf("ReadParts() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReadPartsDirectoryIsAnError(t *testing.T) {
	fsys := fstest.MapFS{"_legacy.md/x": &fstest.MapFile{}}
	if _, err := upgradenotes.ReadParts(fsys); err == nil {
		t.Error("ReadParts returned no error for a directory named _legacy.md")
	}
}

// note returns a note that passes Check, with the given id and date.
func note(id, date string) upgradenotes.Note {
	return upgradenotes.Note{
		ID:         id,
		Date:       date,
		Components: []string{"ralph"},
		Since:      []string{"ralph unreleased"},
		Title:      "title of " + id,
		Change:     "#1. Change of " + id + ".\n",
		Run:        "`ralph up`.\n",
		Verify:     "`ralph version` prints it.\n",
	}
}

// headingIDs returns the ids of the notes note built, in the order their
// headings appear in page.
func headingIDs(page string) []string {
	var out []string
	for line := range strings.SplitSeq(page, "\n") {
		if _, title, ok := strings.Cut(line, ": title of "); ok && strings.HasPrefix(line, "## ") {
			out = append(out, title)
		}
	}
	return out
}

// checkGolden compares got with testdata/name, or writes got there under
// -update.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v; run go test ./upgradenotes/ -update to write it", path, err)
	}
	if got != string(want) {
		t.Errorf(
			"output differs from %s: %s\nrun go test ./upgradenotes/ -update if the change is right",
			path,
			firstDiff(got, string(want)),
		)
	}
}

// firstDiff describes the first line where got and want differ.
func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		gl, wl := lineAt(g, i), lineAt(w, i)
		if gl != wl {
			return fmt.Sprintf("line %d:\n got: %s\nwant: %s", i+1, gl, wl)
		}
	}
	return "same lines"
}

// lineAt returns line i quoted, or "(no line)" past the end.
func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return strconv.Quote(lines[i])
	}
	return "(no line)"
}
