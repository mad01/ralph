package upgradenotes_test

import (
	"strings"
	"testing"

	"github.com/mad01/ralph/upgradenotes"
)

// TestHintGolden renders the six notes in testdata as an update of one
// source brings them: newest first, as Added returns them.
func TestHintGolden(t *testing.T) {
	added, err := upgradenotes.Added(nil, loadTestdata(t), "")
	if err != nil {
		t.Fatalf("Added: %v", err)
	}
	checkGolden(t, "hint.golden", upgradenotes.Hint("thismoon", added))
}

func TestHintNoNotes(t *testing.T) {
	if got := upgradenotes.Hint("thismoon", nil); got != "" {
		t.Errorf("Hint(no notes) = %q, want empty", got)
	}
}

func TestHintOneNote(t *testing.T) {
	want := "1 new upgrade note from dotfiles:\n" +
		"\n" +
		"2026-12-01 ralph: title of a\n" +
		"  Change:\n" +
		"    #1. Change of a.\n" +
		"  Run:\n" +
		"    `ralph up`.\n" +
		"  Verify:\n" +
		"    `ralph version` prints it.\n"
	got := upgradenotes.Hint("dotfiles", []upgradenotes.Note{note("a", "2026-12-01")})
	if got != want {
		t.Errorf("Hint() = %q, want %q", got, want)
	}
}

// TestHintSeveralNotes checks the count, that the notes keep the order given,
// and that a run of several lines keeps its blank line with no trailing
// spaces.
func TestHintSeveralNotes(t *testing.T) {
	steps := note("steps", "2026-11-01")
	steps.Components = []string{"belt", "speak"}
	steps.Run = "in order:\n\n1. `ralph up`\n2. `belt doctor`\n"
	notes := []upgradenotes.Note{note("first", "2026-11-20"), steps, note("last", "2026-12-01")}

	got := upgradenotes.Hint("thismoon", notes)

	if first, _, _ := strings.Cut(got, "\n"); first != "3 new upgrade notes from thismoon:" {
		t.Errorf("first line = %q", first)
	}
	wantRun := "  Run:\n    in order:\n\n    1. `ralph up`\n    2. `belt doctor`\n  Verify:\n"
	if !strings.Contains(got, wantRun) {
		t.Errorf("hint lacks the run as\n%s\ngot:\n%s", wantRun, got)
	}
	if !strings.Contains(got, "\n2026-11-01 belt, speak: title of steps\n") {
		t.Errorf("hint lacks the heading of steps:\n%s", got)
	}
	order := []int{
		strings.Index(got, "title of first"),
		strings.Index(got, "title of steps"),
		strings.Index(got, "title of last"),
	}
	if order[0] < 0 || order[0] >= order[1] || order[1] >= order[2] {
		t.Errorf("notes out of the order given, offsets %v:\n%s", order, got)
	}
	for i, line := range strings.Split(got, "\n") {
		if strings.TrimRight(line, " ") != line {
			t.Errorf("line %d has trailing spaces: %q", i+1, line)
		}
	}
}

// TestListUsesTitle checks that List puts its title on the first line and the
// notes below it in the form Hint gives them.
func TestListUsesTitle(t *testing.T) {
	notes := []upgradenotes.Note{note("a", "2026-12-01")}
	got := upgradenotes.List("1 upgrade note for ralph:", notes)

	hint := upgradenotes.Hint("dotfiles", notes)
	_, hintBody, _ := strings.Cut(hint, "\n")
	if want := "1 upgrade note for ralph:\n" + hintBody; got != want {
		t.Errorf("List() = %q, want %q", got, want)
	}
	if got := upgradenotes.List("title", nil); got != "" {
		t.Errorf("List(no notes) = %q, want empty", got)
	}
}

func TestHintHasNoColourOrMarkdown(t *testing.T) {
	got := upgradenotes.Hint("thismoon", loadTestdata(t))
	for _, mark := range []string{"\x1b[", "## ", "**"} {
		if strings.Contains(got, mark) {
			t.Errorf("hint holds %q", mark)
		}
	}
}
