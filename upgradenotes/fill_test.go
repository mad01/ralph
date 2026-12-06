package upgradenotes_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/ralph/upgradenotes"
)

// TestFillTestdataChangesOneScalar fills the two real unreleased notes. The
// result must equal the file with only the since item edited, and must still
// parse and pass Check.
func TestFillTestdataChangesOneScalar(t *testing.T) {
	for _, tt := range []struct{ file, component string }{
		{beltGuard + ".yaml", "belt"},
		{harvestNew + ".yaml", "harvest"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			data := readTestdata(t, tt.file)
			got, changed, err := upgradenotes.Fill(data, tt.component, "v2.13.0")
			if err != nil || !changed {
				t.Fatalf("Fill = changed %t, err %v; want changed, no error", changed, err)
			}
			want := bytes.Replace(data,
				[]byte("since: ["+tt.component+" unreleased]"),
				[]byte("since: ["+tt.component+" 2.13.0]"), 1)
			if !bytes.Equal(got, want) {
				t.Errorf("Fill result differs from the file with one item edited:\n%s", got)
			}
			n, err := upgradenotes.Parse(tt.file, got)
			if err != nil {
				t.Fatalf("Parse(filled): %v", err)
			}
			for _, p := range upgradenotes.Check([]upgradenotes.Note{n}, upgradenotes.CheckOptions{}) {
				t.Errorf("Check(filled): %s", p)
			}
			if want := []string{tt.component + " 2.13.0"}; !slices.Equal(n.Since, want) {
				t.Errorf("filled Since = %v, want %v", n.Since, want)
			}
		})
	}
}

func TestFillForms(t *testing.T) {
	tests := []struct{ name, since, want string }{
		{"flow plain", "since: [belt unreleased]", "since: [belt 1.2.3]"},
		{"flow single-quoted", "since: ['belt unreleased']", "since: ['belt 1.2.3']"},
		{"flow double-quoted", `since: ["belt unreleased"]`, `since: ["belt 1.2.3"]`},
		{"block plain", "since:\n  - belt unreleased", "since:\n  - belt 1.2.3"},
		{"block single-quoted", "since:\n  - 'belt unreleased'", "since:\n  - 'belt 1.2.3'"},
		{"block double-quoted", "since:\n  - \"belt unreleased\"", "since:\n  - \"belt 1.2.3\""},
		{"block without indent", "since:\n- belt unreleased", "since:\n- belt 1.2.3"},
		{
			"other component left alone",
			"since: [harvest unreleased, belt unreleased]",
			"since: [harvest unreleased, belt 1.2.3]",
		},
		{
			"line comment kept",
			"since: [belt unreleased] # filled at release",
			"since: [belt 1.2.3] # filled at release",
		},
		{
			"wide character ahead on the line",
			`since: ["ä 1.0.0", belt unreleased]`,
			`since: ["ä 1.0.0", belt 1.2.3]`,
		},
		{
			"item twice",
			"since: [belt unreleased, belt unreleased]",
			"since: [belt 1.2.3, belt 1.2.3]",
		},
	}
	for _, tt := range tests {
		for _, eol := range []string{"\n", "\r\n"} {
			t.Run(tt.name+strings.ReplaceAll(eol, "\n", `\n`), func(t *testing.T) {
				data := []byte(strings.ReplaceAll(noteWith(tt.since), "\n", eol))
				want := []byte(strings.ReplaceAll(noteWith(tt.want), "\n", eol))
				got, changed, err := upgradenotes.Fill(data, "belt", "1.2.3")
				if err != nil || !changed {
					t.Fatalf("Fill = changed %t, err %v; want changed, no error", changed, err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("Fill =\n%s\nwant\n%s", got, want)
				}
				n, err := upgradenotes.Parse("belt-guard.yaml", got)
				if err != nil {
					t.Fatalf("Parse(filled): %v", err)
				}
				if !slices.Contains(n.Since, "belt 1.2.3") {
					t.Errorf("filled Since = %v, want it to hold belt 1.2.3", n.Since)
				}
			})
		}
	}
}

func TestFillWithoutMatchReturnsInput(t *testing.T) {
	inputs := map[string][]byte{
		"released":                 []byte(noteWith("since: [belt 1.0.0]")),
		"main only":                []byte(noteWith("since: [main only]")),
		"other component":          []byte(noteWith("since: [harvest unreleased]")),
		"longer component":         []byte(noteWith("since: [beltx unreleased]")),
		"empty list":               []byte(noteWith("since: []")),
		"no since key":             []byte(noteWith("")),
		"since is text":            []byte(noteWith("since: belt unreleased")),
		"real note, released":      readTestdata(t, ralphState+".yaml"),
		"real note, main only":     readTestdata(t, harvestRemoved+".yaml"),
		"real note, other release": readTestdata(t, harvestNew+".yaml"),
	}
	for name, data := range inputs {
		t.Run(name, func(t *testing.T) {
			orig := bytes.Clone(data)
			got, changed, err := upgradenotes.Fill(data, "belt", "1.2.3")
			if err != nil {
				t.Fatalf("Fill: %v", err)
			}
			if changed || !bytes.Equal(got, orig) {
				t.Errorf("Fill = changed %t, equal %t; want the input back unchanged",
					changed, bytes.Equal(got, orig))
			}
		})
	}
}

func TestFillErrors(t *testing.T) {
	good := []byte(noteWith("since: [belt unreleased]"))
	tests := []struct {
		name               string
		data               []byte
		component, release string
		want               error  // the error wraps this, when set
		wantText           string // and holds this, when set
	}{
		{"empty component", good, "", "1.2.3", upgradenotes.ErrNoComponent, ""},
		{"empty release", good, "belt", "", upgradenotes.ErrVersion, ""},
		{"two-part release", good, "belt", "1.2", upgradenotes.ErrVersion, ""},
		{"prerelease", good, "belt", "1.2.3-rc1", upgradenotes.ErrVersion, ""},
		{"leading zero", good, "belt", "01.2.3", upgradenotes.ErrVersion, ""},
		{"not YAML", []byte("since: [belt unreleased\n"), "belt", "1.2.3", nil, ""},
		{
			"block scalar item",
			[]byte(noteWith("since:\n  - |-\n    belt unreleased")),
			"belt", "1.2.3", nil, "cannot edit",
		},
		{
			"escape in item",
			[]byte(noteWith(`since: ["belt\x20unreleased"]`)),
			"belt", "1.2.3", nil, "cannot edit",
		},
		{
			"item over two lines",
			[]byte(noteWith("since:\n  - belt\n    unreleased")),
			"belt", "1.2.3", nil, "cannot edit",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := upgradenotes.Fill(tt.data, tt.component, tt.release)
			if err == nil {
				t.Fatal("Fill: want an error, got nil")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("Fill error %q: want it to wrap %v", err, tt.want)
			}
			if tt.wantText != "" && !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("Fill error %q: want it to hold %q", err, tt.wantText)
			}
		})
	}
}

// noteWith returns a note file with the given since block. A comment and the
// change text hold "belt unreleased" ahead of the since list, so an edit by
// text match would hit them first.
func noteWith(since string) string {
	return `id: belt-guard
date: 2026-11-20
components: [belt, harvest]
title: main-checkout guard
# belt unreleased until the release fills it in
change: |
  belt unreleased: belt now refuses an edit in a main checkout (#511).
` + since + `
run: |
  ralph up
verify: |
  belt doctor
`
}
