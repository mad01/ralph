package upgradenotes_test

import (
	"strings"
	"testing"

	"github.com/mad01/ralph/upgradenotes"
)

// goodNote is the note form from the ticket. Each case below breaks it one way.
func goodNote() upgradenotes.Note {
	return upgradenotes.Note{
		ID:         "belt-main-checkout-guard",
		Date:       "2026-11-20",
		Components: []string{"belt"},
		Since:      []string{"belt unreleased"},
		Title:      "main-checkout guard",
		Change:     "belt now refuses an edit in a main checkout (#511).",
		Run:        "ralph up\n",
		Verify:     "belt doctor\n",
		File:       "belt-main-checkout-guard.yaml",
	}
}

func TestCheckRules(t *testing.T) {
	released := upgradenotes.CheckOptions{Components: []string{"belt", "ralph"}}
	tests := []struct {
		name   string
		edit   func(*upgradenotes.Note)
		opts   upgradenotes.CheckOptions
		wantIn string // the one problem's message holds this; "" wants no problem
	}{
		{"good note", func(*upgradenotes.Note) {}, upgradenotes.CheckOptions{}, ""},
		{"good note, allowed set", func(*upgradenotes.Note) {}, released, ""},
		{"id missing", func(n *upgradenotes.Note) { n.ID = "" }, released, "id is missing"},
		{"id with capitals", func(n *upgradenotes.Note) {
			n.ID, n.File = "Belt-Guard", "Belt-Guard.yaml"
		}, released, "lowercase letters"},
		{"id with underscore", func(n *upgradenotes.Note) {
			n.ID, n.File = "belt_guard", "belt_guard.yaml"
		}, released, "lowercase letters"},
		{"id starts with dash", func(n *upgradenotes.Note) {
			n.ID, n.File = "-belt", "-belt.yaml"
		}, released, "start with a letter or digit"},
		{"id differs from file name", func(n *upgradenotes.Note) {
			n.ID = "belt-guard"
		}, released, "differs from the file name"},
		{"date missing", func(n *upgradenotes.Note) { n.Date = "" }, released, "date is missing"},
		{
			"date not real",
			func(n *upgradenotes.Note) { n.Date = "2026-02-30" },
			released,
			"not a real date",
		},
		{
			"date short form",
			func(n *upgradenotes.Note) { n.Date = "2026-1-5" },
			released,
			"YYYY-MM-DD",
		},
		{
			"date other order",
			func(n *upgradenotes.Note) { n.Date = "20/11/2026" },
			released,
			"YYYY-MM-DD",
		},
		{"date with time", func(n *upgradenotes.Note) {
			n.Date = "2026-11-20T10:00:00Z"
		}, released, "YYYY-MM-DD"},
		{
			"components missing",
			func(n *upgradenotes.Note) { n.Components = nil },
			released,
			"components is missing",
		},
		{"components empty item", func(n *upgradenotes.Note) {
			n.Components = []string{"belt", " "}
		}, released, "components item 2 is empty"},
		{
			"title missing",
			func(n *upgradenotes.Note) { n.Title = "" },
			released,
			"title is missing",
		},
		{
			"change missing",
			func(n *upgradenotes.Note) { n.Change = "" },
			released,
			"change is missing",
		},
		{"run blank", func(n *upgradenotes.Note) { n.Run = "  \n" }, released, "run is missing"},
		{
			"verify missing",
			func(n *upgradenotes.Note) { n.Verify = "" },
			released,
			"verify is missing",
		},
		{"change without pull request", func(n *upgradenotes.Note) {
			n.Change = "belt now refuses an edit in a main checkout."
		}, released, "name the pull request"},
		{"title with escape", func(n *upgradenotes.Note) {
			n.Title = "guard\x1b[2J"
		}, released, "title holds a control character"},
		{"change with C1 control", func(n *upgradenotes.Note) {
			n.Change = "(#511) \u009b2J"
		}, released, "change holds a control character"},
		{"run with clipboard sequence", func(n *upgradenotes.Note) {
			n.Run = "ralph up\x1b]52;c;ZXZpbA==\x07\n"
		}, released, "run holds a control character"},
		{"verify with DEL", func(n *upgradenotes.Note) {
			n.Verify = "belt doctor\x7f\n"
		}, released, "verify holds a control character"},
		{"run with tab and newlines", func(n *upgradenotes.Note) {
			n.Run = "in order:\n\n\tralph up\n"
		}, released, ""},
		{
			"since missing",
			func(n *upgradenotes.Note) { n.Since = nil },
			released,
			"since is missing",
		},
		{
			"since main only",
			func(n *upgradenotes.Note) { n.Since = []string{"main only"} },
			released,
			"",
		},
		{"since version", func(n *upgradenotes.Note) {
			n.Since = []string{"belt 2.12.0", "ralph 0.4.0"}
		}, released, ""},
		{"since version with v", func(n *upgradenotes.Note) {
			n.Since = []string{"belt v2.12.0"}
		}, released, `since item "belt v2.12.0" must be`},
		{"since two-part version", func(n *upgradenotes.Note) {
			n.Since = []string{"belt 2.12"}
		}, released, "must be"},
		{"since leading zero", func(n *upgradenotes.Note) {
			n.Since = []string{"belt 2.012.0"}
		}, released, "must be"},
		{"since prerelease", func(n *upgradenotes.Note) {
			n.Since = []string{"belt 2.12.0-rc1"}
		}, released, "must be"},
		{"since bare unreleased", func(n *upgradenotes.Note) {
			n.Since = []string{"unreleased"}
		}, released, "must be"},
		{"since main only, capital", func(n *upgradenotes.Note) {
			n.Since = []string{"Main only"}
		}, released, "must be"},
		{"since two spaces", func(n *upgradenotes.Note) {
			n.Since = []string{"belt  unreleased"}
		}, released, "must be"},
		{"since component outside set", func(n *upgradenotes.Note) {
			n.Since = []string{"harvest unreleased"}
		}, released, `names component "harvest", which is not one of: belt, ralph`},
		{"since any component without set", func(n *upgradenotes.Note) {
			n.Since = []string{"harvest unreleased"}
		}, upgradenotes.CheckOptions{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := goodNote()
			tt.edit(&n)
			problems := upgradenotes.Check([]upgradenotes.Note{n}, tt.opts)
			if tt.wantIn == "" {
				if len(problems) != 0 {
					t.Fatalf("Check = %v, want no problems", problems)
				}
				return
			}
			if len(problems) != 1 {
				t.Fatalf("Check = %v, want one problem holding %q", problems, tt.wantIn)
			}
			p := problems[0]
			if p.File != n.File {
				t.Errorf("problem file = %q, want %q", p.File, n.File)
			}
			if !strings.Contains(p.Message, tt.wantIn) {
				t.Errorf("problem = %q, want it to hold %q", p.Message, tt.wantIn)
			}
		})
	}
}

func TestCheckDuplicateID(t *testing.T) {
	first, second := goodNote(), goodNote()
	first.File = "notes/belt-main-checkout-guard.yaml"
	second.File = "archive/belt-main-checkout-guard.yaml"

	problems := upgradenotes.Check([]upgradenotes.Note{first, second}, upgradenotes.CheckOptions{})
	if len(problems) != 1 {
		t.Fatalf("Check = %v, want one problem", problems)
	}
	p := problems[0]
	if p.File != second.File || !strings.Contains(p.Message, "also the id of "+first.File) {
		t.Errorf("Check = %v, want the duplicate reported on %s", p, second.File)
	}
}

// An empty note has eight faults. Each is one problem, and an empty change
// does not also count as a change without a pull request.
func TestCheckReportsOneProblemPerFault(t *testing.T) {
	problems := upgradenotes.Check(
		[]upgradenotes.Note{{File: "x.yaml"}},
		upgradenotes.CheckOptions{},
	)
	if len(problems) != 8 {
		t.Errorf("Check(empty note) = %d problems, want 8:\n%v", len(problems), problems)
	}
	for _, p := range problems {
		if p.File != "x.yaml" {
			t.Errorf("problem %v: file = %q, want x.yaml", p, p.File)
		}
	}
}

func TestProblemString(t *testing.T) {
	p := upgradenotes.Problem{File: "x.yaml", Message: "date is missing"}
	if got, want := p.String(), "x.yaml: date is missing"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
