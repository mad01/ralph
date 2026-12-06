// Package adrcheck checks the links between the code and the decision records
// in docs/adr/. A record is a file docs/adr/NNNN-slug.md. Code, docs and
// CLAUDE.md point at it as docs/adr/NNNN: the number, no slug.
//
// Check reports a pointer that names no record, an accepted record that
// nothing outside docs/adr/ points at, and two records that share a number.
// The caller passes the repository as an fs.FS, so tests can hand it a map.
package adrcheck

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

const (
	// recordDir holds the records. Files under it are no pointer source.
	recordDir = "docs/adr"
	// statusLabel opens the line that carries a record's status.
	statusLabel = "**Status:**"
	// ownPackage is this package's directory. Its tests hold fixture pointers
	// that name no real record, so they are no pointer source either.
	ownPackage = "internal/adrcheck"
)

var (
	pointerPattern = regexp.MustCompile(`\b` + recordDir + `/(\d{4})\b`)
	recordName     = regexp.MustCompile(`^(\d{4})-[^/]+\.md$`)
	textExtensions = map[string]bool{
		".go": true, ".md": true, ".toml": true, ".yaml": true, ".yml": true, ".sh": true,
	}
)

// Problem is one broken link between the code and the records.
type Problem struct {
	Path    string // slash-separated path from the repository root
	Line    int    // 1-based line of the pointer; 0 when the problem is a whole record
	Message string
}

// String formats the problem as "path:line: message", or "path: message" for
// a whole record.
func (p Problem) String() string {
	if p.Line == 0 {
		return p.Path + ": " + p.Message
	}
	return fmt.Sprintf("%s:%d: %s", p.Path, p.Line, p.Message)
}

// record is one file in recordDir whose name carries a number.
type record struct {
	path     string
	accepted bool // its status starts with Accepted
}

// pointer is one docs/adr/NNNN reference outside recordDir.
type pointer struct {
	path   string
	line   int
	number string
}

// Check walks fsys, rooted at a repository, and returns every problem sorted
// by path and line. No problems means every pointer resolves and every
// accepted record is pointed at. An error means the walk or a read failed.
func Check(fsys fs.FS) ([]Problem, error) {
	records, pointers, err := scan(fsys)
	if err != nil {
		return nil, err
	}
	problems := sharedNumbers(records)
	problems = append(problems, danglingPointers(records, pointers)...)
	problems = append(problems, unpointedRecords(records, pointers)...)
	slices.SortFunc(problems, func(a, b Problem) int {
		return cmp.Or(
			cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Message, b.Message),
		)
	})
	return problems, nil
}

// scan reads every text file in fsys once. It returns the records keyed by
// number, in path order, and every pointer outside recordDir.
func scan(fsys fs.FS) (map[string][]record, []pointer, error) {
	records := map[string][]record{}
	var pointers []pointer
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || nestedCheckout(fsys, p) {
				return fs.SkipDir
			}
			return nil
		}
		if !isText(p) {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(p, recordDir+"/"):
			addRecord(records, p, data)
		case !isOwnTest(p):
			pointers = append(pointers, findPointers(p, data)...)
		}
		return nil
	})
	return records, pointers, err
}

// nestedCheckout reports whether dir is a git checkout below the root, such
// as a linked worktree an agent keeps inside the repo. Its files are another
// copy of the tree, not part of this one.
func nestedCheckout(fsys fs.FS, dir string) bool {
	if dir == "." {
		return false
	}
	_, err := fs.Stat(fsys, path.Join(dir, ".git"))
	return err == nil
}

// addRecord adds p to records when it sits straight in recordDir and its name
// carries a number. Any other file under recordDir is ignored.
func addRecord(records map[string][]record, p string, data []byte) {
	m := recordName.FindStringSubmatch(path.Base(p))
	if m == nil || path.Dir(p) != recordDir {
		return
	}
	records[m[1]] = append(records[m[1]], record{path: p, accepted: isAccepted(data)})
}

// isText reports whether p is a file kind that can hold a pointer.
func isText(p string) bool {
	return textExtensions[path.Ext(p)] || path.Base(p) == "Makefile"
}

// isOwnTest reports whether p is a test file of this package.
func isOwnTest(p string) bool {
	return path.Dir(p) == ownPackage && strings.HasSuffix(p, "_test.go")
}

// isAccepted reports whether the record's first status line starts with
// Accepted, which also covers "Accepted, amended YYYY-MM-DD".
func isAccepted(data []byte) bool {
	for line := range strings.Lines(string(data)) {
		if rest, ok := strings.CutPrefix(line, statusLabel); ok {
			return strings.HasPrefix(strings.TrimSpace(rest), "Accepted")
		}
	}
	return false
}

// findPointers returns every pointer in one file.
func findPointers(p string, data []byte) []pointer {
	var out []pointer
	lineNo := 0
	for line := range strings.Lines(string(data)) {
		lineNo++
		for _, m := range pointerPattern.FindAllStringSubmatch(line, -1) {
			out = append(out, pointer{path: p, line: lineNo, number: m[1]})
		}
	}
	return out
}

// sharedNumbers reports each record whose number an earlier record in path
// order already uses.
func sharedNumbers(records map[string][]record) []Problem {
	var problems []Problem
	for number, recs := range records {
		for _, r := range recs[1:] {
			problems = append(problems, Problem{
				Path:    r.path,
				Message: fmt.Sprintf("record number %s is also used by %s", number, recs[0].path),
			})
		}
	}
	return problems
}

// danglingPointers reports each pointer whose number has no record file.
func danglingPointers(records map[string][]record, pointers []pointer) []Problem {
	var problems []Problem
	for _, ptr := range pointers {
		if len(records[ptr.number]) == 0 {
			problems = append(problems, Problem{
				Path:    ptr.path,
				Line:    ptr.line,
				Message: fmt.Sprintf("%s/%s names no record", recordDir, ptr.number),
			})
		}
	}
	return problems
}

// unpointedRecords reports each accepted record that no pointer names.
func unpointedRecords(records map[string][]record, pointers []pointer) []Problem {
	pointed := map[string]bool{}
	for _, ptr := range pointers {
		pointed[ptr.number] = true
	}
	var problems []Problem
	for number, recs := range records {
		if pointed[number] {
			continue
		}
		for _, r := range recs {
			if r.accepted {
				problems = append(problems, Problem{
					Path:    r.path,
					Message: "accepted record has no pointer from outside " + recordDir + "/",
				})
			}
		}
	}
	return problems
}
