package adrcheck

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"
)

// repoRoot is the repository this package sits in, as upgradenotes reaches
// docs/UPGRADING.md: two levels up from the package directory.
const repoRoot = "../.."

// TestRepoPointers is the gate: a pull request that adds a pointer with no
// record, or an accepted record nothing points at, fails here.
func TestRepoPointers(t *testing.T) {
	problems, err := Check(os.DirFS(repoRoot))
	if err != nil {
		t.Fatalf("checking %s: %v", repoRoot, err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

const (
	acceptedRecord   = "# ADR-0001: a rule\n\n**Date:** 2026-12-06\n**Status:** Accepted\n"
	amendedRecord    = "# ADR-0001: a rule\n\n**Status:** Accepted, amended 2026-12-07\n"
	supersededRecord = "# ADR-0001: a rule\n\n**Status:** Superseded by ADR-0002\n"
	pointerComment   = "package a\n\n// The rule holds here (docs/adr/0001).\n"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "clean",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": acceptedRecord,
				"internal/a/a.go":         pointerComment,
			},
		},
		{
			name:  "no records and no pointers",
			files: map[string]string{"internal/a/a.go": "package a\n"},
		},
		{
			name:  "pointer names no record",
			files: map[string]string{"internal/a/a.go": pointerComment},
			want:  []string{"internal/a/a.go:3: docs/adr/0001 names no record"},
		},
		{
			name: "accepted record with no pointer",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": acceptedRecord,
				"internal/a/a.go":         "package a\n",
			},
			want: []string{
				"docs/adr/0001-a-rule.md: accepted record has no pointer from outside docs/adr/",
			},
		},
		{
			name: "amended record still needs a pointer",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": amendedRecord,
			},
			want: []string{
				"docs/adr/0001-a-rule.md: accepted record has no pointer from outside docs/adr/",
			},
		},
		{
			name: "a pointer inside docs/adr does not count",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": acceptedRecord + "\nSee docs/adr/0001.\n",
				"docs/adr/README.md":      "Start at docs/adr/0001.\n",
			},
			want: []string{
				"docs/adr/0001-a-rule.md: accepted record has no pointer from outside docs/adr/",
			},
		},
		{
			name: "superseded record needs no pointer",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": supersededRecord,
			},
		},
		{
			name: "two records share a number",
			files: map[string]string{
				"docs/adr/0001-a-rule.md":  acceptedRecord,
				"docs/adr/0001-another.md": acceptedRecord,
				"CLAUDE.md":                "- A rule (docs/adr/0001)\n",
			},
			want: []string{
				"docs/adr/0001-another.md: record number 0001 is also used by docs/adr/0001-a-rule.md",
			},
		},
		{
			name: "a pointer from CLAUDE.md, a Makefile or YAML counts",
			files: map[string]string{
				"docs/adr/0001-a-rule.md":  acceptedRecord,
				"docs/adr/0002-b-rule.md":  acceptedRecord,
				"docs/adr/0003-c-rule.md":  acceptedRecord,
				"CLAUDE.md":                "- A rule (docs/adr/0001)\n",
				"Makefile":                 "# Keep this target (docs/adr/0002).\n",
				".github/workflows/ci.yml": "# Pinned on purpose (docs/adr/0003).\n",
			},
		},
		{
			name: "a file that is not text is no pointer source",
			files: map[string]string{
				"docs/adr/0001-a-rule.md": acceptedRecord,
				"ralph":                   "docs/adr/0001",
				"docs/diagram.png":        "docs/adr/0001",
			},
			want: []string{
				"docs/adr/0001-a-rule.md: accepted record has no pointer from outside docs/adr/",
			},
		},
		{
			name: ".git and this package's tests are no pointer source",
			files: map[string]string{
				".git/COMMIT_EDITMSG.md":          "docs/adr/0009\n",
				"internal/adrcheck/x_test.go":     "// docs/adr/0009\n",
				"internal/adrcheck/sub/x_test.go": "// docs/adr/0009\n",
			},
			want: []string{
				"internal/adrcheck/sub/x_test.go:1: docs/adr/0009 names no record",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problems, err := Check(mapFS(tt.files))
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			got := make([]string, 0, len(problems))
			for _, p := range problems {
				got = append(got, p.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("problems:\n got  %q\n want %q", got, tt.want)
			}
		})
	}
}

// mapFS turns file contents keyed by path into an in-memory repository.
func mapFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestCheckSkipsNestedCheckout(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/adr/0001-a.md": {Data: []byte("# ADR-0001: a\n\n**Status:** Accepted\n")},
		"main.go":            {Data: []byte("// rule (docs/adr/0001)\n")},
		// A linked worktree inside the repo: a second copy with a stale pointer.
		".claude/worktrees/x/.git":               {Data: []byte("gitdir: elsewhere\n")},
		".claude/worktrees/x/docs/adr/0001-a.md": {Data: []byte("# ADR-0001: a\n\n**Status:** Accepted\n")},
		".claude/worktrees/x/main.go":            {Data: []byte("// rule (docs/adr/0009)\n")},
	}
	problems, err := Check(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Errorf("Check() = %v, want no problems", problems)
	}
}
