package upgradenotes

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Added returns the notes an update brought: the notes in after whose File is
// not in beforeFiles and whose date is on or after cutoff. beforeFiles holds
// the names of the note files the checkout had before the update, in the form
// File takes, such as x.yaml. The file name is the identity, not the id, so a
// note whose id differs from its file name still matches its own file.
//
// cutoff is a date as YYYY-MM-DD, or empty for no date rule. Pass the commit
// date of the old checkout only when beforeFiles is empty, the day a repo
// first gains its note files: notes converted from a page the machine already
// had would all look new. With note files before the update, pass "", so a
// note is new when its file is new, even when it merged days after its date.
//
// The notes come newest first, and notes of one date keep their order in
// after. Dates compare as YYYY-MM-DD text.
func Added(beforeFiles []string, after []Note, cutoff string) ([]Note, error) {
	if cutoff != "" {
		if _, err := time.Parse(time.DateOnly, cutoff); err != nil {
			return nil, fmt.Errorf("upgradenotes: cutoff %q is not a date as YYYY-MM-DD: %w",
				cutoff, err)
		}
	}
	seen := make(map[string]bool, len(beforeFiles))
	for _, name := range beforeFiles {
		seen[name] = true
	}
	var added []Note
	for _, n := range after {
		// Every date is on or after the empty cutoff.
		if !seen[n.File] && n.Date >= cutoff {
			added = append(added, n)
		}
	}
	SortNewestFirst(added)
	return added, nil
}

// Range picks the notes of one component between two releases.
type Range struct {
	// Component is the component a note must name in Components.
	Component string
	// From is the release the machine had, as X.Y.Z or vX.Y.Z. The range
	// leaves it out. Empty sets no lower bound.
	From string
	// To is the release the machine moves to, as X.Y.Z or vX.Y.Z. The range
	// takes it in. Empty sets no upper bound: the range reaches main, so notes
	// no release carries yet count too.
	To string
}

// InRange returns the notes that name r.Component in Components and fall in r,
// newest first. A note whose since item for the component is
// "<component> X.Y.Z" falls in r when From < X.Y.Z <= To; with two such items
// the lower version counts. A note with no release for the component, because
// its item says unreleased or the note says "main only", falls in r only when
// To is empty. A note with neither falls in no range.
//
// InRange returns ErrVersion for a From or To that is not a version, and
// ErrNoComponent for an empty Component.
func InRange(notes []Note, r Range) ([]Note, error) {
	b, err := r.bounds()
	if err != nil {
		return nil, err
	}
	var picked []Note
	for _, n := range notes {
		if !slices.Contains(n.Components, r.Component) {
			continue
		}
		if entry, ok := sinceOf(n, r.Component); ok && b.holds(entry) {
			picked = append(picked, n)
		}
	}
	SortNewestFirst(picked)
	return picked, nil
}

// bounds is a Range with its versions read. A nil bound is open.
type bounds struct {
	from, to *version
}

func (r Range) bounds() (bounds, error) {
	if r.Component == "" {
		return bounds{}, ErrNoComponent
	}
	from, err := boundVersion("from", r.From)
	if err != nil {
		return bounds{}, err
	}
	to, err := boundVersion("to", r.To)
	if err != nil {
		return bounds{}, err
	}
	return bounds{from: from, to: to}, nil
}

// boundVersion reads one bound of a Range. Empty text is an open bound.
func boundVersion(name, text string) (*version, error) {
	if text == "" {
		return nil, nil
	}
	v, ok := parseVersionArg(text)
	if !ok {
		return nil, fmt.Errorf("%w: %s %q", ErrVersion, name, text)
	}
	return &v, nil
}

// holds reports whether a note whose state for the component is entry falls
// in b.
func (b bounds) holds(entry sinceEntry) bool {
	if entry.state != sinceReleased {
		return b.to == nil
	}
	return (b.from == nil || b.from.compare(entry.version) < 0) &&
		(b.to == nil || entry.version.compare(*b.to) <= 0)
}

// sinceOf returns the earliest state note n gives component: a release when a
// since item names one, else unreleased or main only. It reports false when n
// gives the component no state.
func sinceOf(n Note, component string) (sinceEntry, bool) {
	var (
		earliest sinceEntry
		found    bool
	)
	for _, item := range n.Since {
		entry, ok := parseSince(item)
		if !ok || (entry.state != sinceMainOnly && entry.component != component) {
			continue
		}
		if !found || entry.before(earliest) {
			earliest, found = entry, true
		}
	}
	return earliest, found
}

// SortNewestFirst sorts notes in place by date, newest first, and keeps the
// order of notes with the same date. Dates compare as YYYY-MM-DD text.
func SortNewestFirst(notes []Note) {
	slices.SortStableFunc(notes, func(a, b Note) int {
		return strings.Compare(b.Date, a.Date)
	})
}
