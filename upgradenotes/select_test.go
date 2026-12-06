package upgradenotes_test

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/mad01/ralph/upgradenotes"
)

// The six notes in testdata, by date:
//
//	2026-11-24 brain-ask-removed                [brain, ask]     main only
//	2026-11-23 harvest-removed                  [harvest]        main only
//	2026-11-20 belt-main-checkout-guard         [belt]           belt unreleased
//	2026-11-15 harvest-new-tool                 [harvest]        harvest unreleased
//	2026-11-14 srtspec-srt-run-moves            [srtspec, speak] main only
//	2026-11-13 ralph-state-files-follow-config  [ralph]          ralph 0.4.0
const (
	brainRemoved   = "brain-ask-removed"
	harvestRemoved = "harvest-removed"
	beltGuard      = "belt-main-checkout-guard"
	harvestNew     = "harvest-new-tool"
	srtRunMoves    = "srtspec-srt-run-moves"
	ralphState     = "ralph-state-files-follow-config"
)

func TestAddedOnTestdata(t *testing.T) {
	notes := loadTestdata(t)
	all := files(notes)
	tests := []struct {
		name   string
		before []string
		cutoff string
		want   []string
	}{
		{"all new, no cutoff", nil, "", []string{
			brainRemoved, harvestRemoved, beltGuard, harvestNew, srtRunMoves, ralphState,
		}},
		{"none new", all, "", nil},
		{"two new", without(all, brainRemoved+".yaml", harvestRemoved+".yaml"), "", []string{
			brainRemoved, harvestRemoved,
		}},
		{"cutoff on a note's date keeps it", nil, "2026-11-20", []string{
			brainRemoved, harvestRemoved, beltGuard,
		}},
		{"note dated before the cutoff is left out", nil, "2026-11-21", []string{
			brainRemoved, harvestRemoved,
		}},
		{"seen file and cutoff together", []string{brainRemoved + ".yaml"}, "2026-11-20", []string{
			harvestRemoved, beltGuard,
		}},
		{"an id is not a file name", ids(notes), "", []string{
			brainRemoved, harvestRemoved, beltGuard, harvestNew, srtRunMoves, ralphState,
		}},
		{"cutoff after every note", nil, "2026-12-01", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upgradenotes.Added(tt.before, notes, tt.cutoff)
			if err != nil {
				t.Fatalf("Added: %v", err)
			}
			if !slices.Equal(ids(got), tt.want) {
				t.Errorf("Added = %v, want %v", ids(got), tt.want)
			}
		})
	}
}

func TestAddedKeepsInputOrderForOneDate(t *testing.T) {
	after := []upgradenotes.Note{
		{ID: "c", Date: "2026-11-20"},
		{ID: "a", Date: "2026-11-20"},
		{ID: "new", Date: "2026-11-21"},
		{ID: "b", Date: "2026-11-20"},
	}
	got, err := upgradenotes.Added(nil, after, "")
	if err != nil {
		t.Fatalf("Added: %v", err)
	}
	if want := []string{"new", "c", "a", "b"}; !slices.Equal(ids(got), want) {
		t.Errorf("Added = %v, want %v", ids(got), want)
	}
	if want := []string{"c", "a", "new", "b"}; !slices.Equal(ids(after), want) {
		t.Errorf("Added reordered its input to %v, want %v", ids(after), want)
	}
}

// TestAddedMatchesByFileName checks that a note whose id differs from its file
// name is matched by the file: hints run no Check, so such a note must not
// look new after every update.
func TestAddedMatchesByFileName(t *testing.T) {
	after := []upgradenotes.Note{
		{ID: "renamed-id", Date: "2026-11-20", File: "old-name.yaml"},
		{ID: "fresh", Date: "2026-11-21", File: "fresh.yaml"},
	}
	got, err := upgradenotes.Added([]string{"old-name.yaml"}, after, "")
	if err != nil {
		t.Fatalf("Added: %v", err)
	}
	if want := []string{"fresh"}; !slices.Equal(ids(got), want) {
		t.Errorf("Added = %v, want %v", ids(got), want)
	}
}

func TestSortNewestFirst(t *testing.T) {
	notes := []upgradenotes.Note{
		{ID: "b", Date: "2026-11-20"},
		{ID: "old", Date: "2026-11-01"},
		{ID: "a", Date: "2026-11-20"},
		{ID: "new", Date: "2026-12-01"},
	}
	upgradenotes.SortNewestFirst(notes)
	if want := []string{"new", "b", "a", "old"}; !slices.Equal(ids(notes), want) {
		t.Errorf("SortNewestFirst = %v, want %v", ids(notes), want)
	}
}

func TestAddedRejectsBadCutoff(t *testing.T) {
	for _, cutoff := range []string{"2026/11/20", "2026-02-30", "2026-11-20T10:00:00Z"} {
		if _, err := upgradenotes.Added(nil, nil, cutoff); err == nil {
			t.Errorf("Added with cutoff %q: want an error, got nil", cutoff)
		}
	}
}

func TestInRangeOnTestdata(t *testing.T) {
	notes := loadTestdata(t)
	tests := []struct {
		name string
		r    upgradenotes.Range
		want []string
	}{
		{"unreleased, no upper bound", rng("belt", "", ""), []string{beltGuard}},
		{"unreleased, upper bound", rng("belt", "", "9.0.0"), nil},
		{"main only and unreleased up to main", rng("harvest", "", ""), []string{
			harvestRemoved, harvestNew,
		}},
		{"lower bound keeps unreleased", rng("harvest", "1.0.0", ""), []string{
			harvestRemoved, harvestNew,
		}},
		{"main only, upper bound", rng("brain", "", "1.0.0"), nil},
		{"main only, second component", rng("speak", "", ""), []string{srtRunMoves}},
		{"version, open range", rng("ralph", "", ""), []string{ralphState}},
		{"version equals to", rng("ralph", "", "0.4.0"), []string{ralphState}},
		{"version equals from", rng("ralph", "0.4.0", ""), nil},
		{"from equals to", rng("ralph", "0.4.0", "0.4.0"), nil},
		{"version between", rng("ralph", "0.3.9", "0.5.0"), []string{ralphState}},
		{"leading v", rng("ralph", "v0.3.0", "v0.4.0"), []string{ralphState}},
		{"version above to", rng("ralph", "", "0.3.99"), nil},
		{"component no note names", rng("dotfiles", "", ""), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upgradenotes.InRange(notes, tt.r)
			if err != nil {
				t.Fatalf("InRange: %v", err)
			}
			if !slices.Equal(ids(got), tt.want) {
				t.Errorf("InRange(%+v) = %v, want %v", tt.r, ids(got), tt.want)
			}
		})
	}
}

// TestInRangeBeltBetweenVersions fills the real belt note at a release, as
// the release step does, and selects it by version.
func TestInRangeBeltBetweenVersions(t *testing.T) {
	data := readTestdata(t, beltGuard+".yaml")
	filled, _, err := upgradenotes.Fill(data, "belt", "2.13.0")
	if err != nil {
		t.Fatalf("Fill: %v", err)
	}
	n, err := upgradenotes.Parse(beltGuard+".yaml", filled)
	if err != nil {
		t.Fatalf("Parse(filled): %v", err)
	}
	ranges := map[upgradenotes.Range][]string{
		{Component: "belt", From: "2.12.0", To: "2.13.0"}: {beltGuard},
		{Component: "belt", From: "2.12.5"}:               {beltGuard},
		{Component: "belt", From: "2.13.0"}:               nil,
		{Component: "belt", To: "2.12.9"}:                 nil,
	}
	for r, want := range ranges {
		got, err := upgradenotes.InRange([]upgradenotes.Note{n}, r)
		if err != nil {
			t.Fatalf("InRange(%+v): %v", r, err)
		}
		if !slices.Equal(ids(got), want) {
			t.Errorf("InRange(%+v) = %v, want %v", r, ids(got), want)
		}
	}
}

func TestInRangeEdges(t *testing.T) {
	tests := []struct {
		name       string
		components []string
		since      []string
		r          upgradenotes.Range
		want       bool
	}{
		{
			"versions compare as numbers",
			[]string{"belt"},
			[]string{"belt 0.10.0"},
			rng("belt", "0.9.0", "0.10.0"), true,
		},
		{
			"lower of two versions counts",
			[]string{"belt"},
			[]string{"belt 1.2.0", "belt 1.0.0"},
			rng("belt", "1.1.0", ""), false,
		},
		{
			"version beats unreleased",
			[]string{"belt"},
			[]string{"belt unreleased", "belt 1.0.0"},
			rng("belt", "", "1.0.0"), true,
		},
		{
			"version beats main only",
			[]string{"belt"},
			[]string{"main only", "belt 1.0.0"},
			rng("belt", "", "1.0.0"), true,
		},
		{
			"only another component's version",
			[]string{"belt", "ralph"},
			[]string{"ralph 1.0.0"},
			rng("belt", "", ""), false,
		},
		{
			"since names a component the note does not list",
			[]string{"ralph"},
			[]string{"belt 1.0.0"},
			rng("belt", "", ""), false,
		},
		{
			"malformed since item",
			[]string{"belt"},
			[]string{"belt v1.0.0"},
			rng("belt", "", ""), false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := upgradenotes.Note{
				ID: "n", Date: "2026-11-20", Components: tt.components, Since: tt.since,
			}
			got, err := upgradenotes.InRange([]upgradenotes.Note{n}, tt.r)
			if err != nil {
				t.Fatalf("InRange: %v", err)
			}
			if (len(got) == 1) != tt.want {
				t.Errorf("InRange(%+v) = %v, want included = %t", tt.r, ids(got), tt.want)
			}
		})
	}
}

func TestInRangeErrors(t *testing.T) {
	tests := []struct {
		name string
		r    upgradenotes.Range
		want error
	}{
		{"empty component", upgradenotes.Range{To: "1.0.0"}, upgradenotes.ErrNoComponent},
		{
			"two-part from",
			upgradenotes.Range{Component: "belt", From: "1.2"},
			upgradenotes.ErrVersion,
		},
		{"word to", upgradenotes.Range{Component: "belt", To: "main"}, upgradenotes.ErrVersion},
		{
			"leading zero",
			upgradenotes.Range{Component: "belt", From: "01.2.3"},
			upgradenotes.ErrVersion,
		},
		{
			"prerelease",
			upgradenotes.Range{Component: "belt", To: "1.2.3-rc1"},
			upgradenotes.ErrVersion,
		},
		{"two v", upgradenotes.Range{Component: "belt", From: "vv1.2.3"}, upgradenotes.ErrVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := upgradenotes.InRange(nil, tt.r)
			if !errors.Is(err, tt.want) {
				t.Errorf("InRange(%+v) error = %v, want %v", tt.r, err, tt.want)
			}
		})
	}
}

// rng returns the Range for one component from one release to another.
func rng(component, from, to string) upgradenotes.Range {
	return upgradenotes.Range{Component: component, From: from, To: to}
}

func loadTestdata(t *testing.T) []upgradenotes.Note {
	t.Helper()
	notes, err := upgradenotes.Load(os.DirFS("testdata"))
	if err != nil {
		t.Fatalf("Load(testdata): %v", err)
	}
	return notes
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func ids(notes []upgradenotes.Note) []string {
	var out []string
	for _, n := range notes {
		out = append(out, n.ID)
	}
	return out
}

func files(notes []upgradenotes.Note) []string {
	var out []string
	for _, n := range notes {
		out = append(out, n.File)
	}
	return out
}

func without(list []string, drop ...string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(s string) bool {
		return slices.Contains(drop, s)
	})
}
