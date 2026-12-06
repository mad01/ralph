package upgradenotes

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Errors for a bad argument to InRange or Fill.
var (
	ErrVersion     = errors.New("upgradenotes: not a version in the form X.Y.Z")
	ErrNoComponent = errors.New("upgradenotes: component is empty")
)

const (
	// mainOnly is the since item for a change no component release carries.
	mainOnly = "main only"
	// unreleased is the since state of a change no release carries yet.
	unreleased = "unreleased"
	// versionPattern matches X.Y.Z, where X, Y and Z carry no leading zero,
	// as in semver. Each number is a group.
	versionPattern = `(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)`
)

var (
	versionRE = regexp.MustCompile(`^` + versionPattern + `$`)
	// sinceItemRE matches "<component> X.Y.Z" and "<component> unreleased".
	sinceItemRE = regexp.MustCompile(`^(\S+) (` + unreleased + `|` + versionPattern + `)$`)
)

// version is a release version X.Y.Z as three numbers.
type version [3]int

// compare returns -1, 0 or +1 as v sorts before, equal to or after w.
func (v version) compare(w version) int {
	return slices.Compare(v[:], w[:])
}

// String returns the version as X.Y.Z.
func (v version) String() string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

// parseVersion reads a version written as X.Y.Z. It reports false for any
// other text, and for a number too large for an int.
func parseVersion(s string) (version, bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	var v version
	for i, part := range m[1:] {
		n, err := strconv.Atoi(part)
		if err != nil {
			return version{}, false
		}
		v[i] = n
	}
	return v, true
}

// parseVersionArg reads a version a caller passes, which may carry a leading
// v as a release tag does.
func parseVersionArg(s string) (version, bool) {
	return parseVersion(strings.TrimPrefix(s, "v"))
}

// sinceState says which of the three item forms a since item has.
type sinceState int

const (
	sinceReleased sinceState = iota
	sinceUnreleased
	sinceMainOnly
)

// sinceEntry is one since item, read.
type sinceEntry struct {
	state sinceState
	// component is empty for "main only".
	component string
	// version is set when state is sinceReleased.
	version version
}

// parseSince reads one since item. It reports false for an item in no known
// form, so Check and the selection share one reading of the form.
func parseSince(item string) (sinceEntry, bool) {
	if item == mainOnly {
		return sinceEntry{state: sinceMainOnly}, true
	}
	m := sinceItemRE.FindStringSubmatch(item)
	if m == nil {
		return sinceEntry{}, false
	}
	entry := sinceEntry{state: sinceUnreleased, component: m[1]}
	if m[2] == unreleased {
		return entry, true
	}
	v, ok := parseVersion(m[2])
	if !ok {
		return sinceEntry{}, false
	}
	entry.state, entry.version = sinceReleased, v
	return entry, true
}

// before reports whether e is an earlier state than o: a release comes before
// unreleased and main only, and a lower version before a higher one.
func (e sinceEntry) before(o sinceEntry) bool {
	if e.state != o.state {
		return e.state < o.state
	}
	return e.state == sinceReleased && e.version.compare(o.version) < 0
}
