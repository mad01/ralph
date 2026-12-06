package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/internal/testutil"
	"github.com/mad01/ralph/upgradenotes"
)

// hintMarker is in the first line of every upgrade notes hint.
const hintMarker = "new upgrade note"

// allNoteIDs are the six testdata notes, dated 2026-11-13 to 2026-11-24.
var allNoteIDs = []string{
	"ralph-state-files-follow-config", // 2026-11-13
	"srtspec-srt-run-moves",           // 2026-11-14
	"harvest-new-tool",                // 2026-11-15
	"belt-main-checkout-guard",        // 2026-11-20
	"harvest-removed",                 // 2026-11-23
	"brain-ask-removed",               // 2026-11-24
}

// noteSource is a local origin repo for the recipe source moon. Each commit
// has a fixed date, so the cutoff of a move is known.
type noteSource struct {
	t   *testing.T
	dir string
}

// newNoteSource makes the origin repo with an empty recipes dir, uncommitted.
func newNoteSource(t *testing.T) noteSource {
	t.Helper()
	s := noteSource{t: t, dir: filepath.Join(t.TempDir(), "moon")}
	writeRepoFile(t, filepath.Join(s.dir, "recipes", ".gitkeep"), "")
	s.git("", "init", "-q", "-b", "main")
	return s
}

// git runs git in the repo and returns its trimmed output. A date that is not
// empty becomes the author and committer date.
func (s noteSource) git(date string, args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@test",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@test",
	)
	if date != "" {
		stamp := date + "T12:00:00Z"
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// addNotes copies the testdata notes ids into the repo's notes folder.
func (s noteSource) addNotes(ids ...string) {
	s.t.Helper()
	for _, id := range ids {
		name := id + ".yaml"
		writeRepoFile(s.t, s.notePath(id), readTestFile(s.t, filepath.Join(notesTestdata, name)))
	}
}

// notePath returns the path of note id in the repo's notes folder.
func (s noteSource) notePath(id string) string {
	return filepath.Join(s.dir, upgradenotes.DefaultDir, id+".yaml")
}

// commit commits every change on date and returns the new commit.
func (s noteSource) commit(date string) string {
	s.t.Helper()
	s.git(date, "add", "-A")
	s.git(date, "commit", "-q", "-m", "change of "+date)
	return s.git("", "rev-parse", "HEAD")
}

// newHintHome isolates HOME and returns a dotfiles repo cloned from a local
// origin, so `ralph up` and `ralph sync` can pull it.
func newHintHome(t *testing.T) string {
	t.Helper()
	home := isolateHome(t)
	origin := filepath.Join(t.TempDir(), "dotfiles-origin")
	testutil.InitGitRepo(t, origin)
	repo := filepath.Join(home, "dotfiles")
	testutil.RunGitCmd(t, home, "clone", "-q", origin, repo)
	return repo
}

// writeSourceConfig writes a config whose recipe source moon follows origin
// at ref, with update on.
func writeSourceConfig(t *testing.T, repo, origin, ref string) {
	t.Helper()
	writeConfig(t, fmt.Sprintf(`dotfiles_repo_path = %q

[[recipe_sources]]
name = "moon"
url = %q
ref = %q
update = true
`, repo, origin, ref))
}

// runOK runs ralph and fails the test unless it exits zero.
func runOK(t *testing.T, args ...string) runResult {
	t.Helper()
	res := runRalph(t, args...)
	if res.err != nil {
		t.Fatalf("ralph %v: %v\nstdout: %s\nstderr: %s", args, res.err, res.stdout, res.stderr)
	}
	return res
}

// hasHint reports whether the run printed an upgrade notes hint anywhere.
func hasHint(res runResult) bool {
	return strings.Contains(res.stdout, hintMarker) || strings.Contains(res.stderr, hintMarker)
}

// wantHint returns the hint for source moon with the testdata notes ids, in
// the order given.
func wantHint(t *testing.T, ids ...string) string {
	t.Helper()
	var notes []upgradenotes.Note
	for _, id := range ids {
		name := id + ".yaml"
		n, err := upgradenotes.Parse(
			name,
			[]byte(readTestFile(t, filepath.Join(notesTestdata, name))),
		)
		if err != nil {
			t.Fatal(err)
		}
		notes = append(notes, n)
	}
	return upgradenotes.Hint("moon", notes)
}

// checkHint fails the test unless stderr holds want and stdout holds no hint.
func checkHint(t *testing.T, res runResult, want string) {
	t.Helper()
	if !strings.Contains(res.stderr, want) {
		t.Errorf("stderr lacks the hint:\n%s\nwant it to hold:\n%s", res.stderr, want)
	}
	if strings.Contains(res.stdout, hintMarker) {
		t.Errorf("stdout carries a hint:\n%s", res.stdout)
	}
}

// branchSourceAfterPull clones moon on main with two notes at 2026-11-14,
// then adds harvest-removed (2026-11-23) on the origin, not yet pulled.
func branchSourceAfterPull(t *testing.T) noteSource {
	t.Helper()
	repo := newHintHome(t)
	src := newNoteSource(t)
	src.addNotes("ralph-state-files-follow-config", "srtspec-srt-run-moves")
	src.commit("2026-11-14")
	writeSourceConfig(t, repo, src.dir, "main")
	if res := runOK(t, "up"); hasHint(res) {
		t.Errorf("the first clone showed a hint:\n%s", res.stderr)
	}
	src.addNotes("harvest-removed")
	src.commit("2026-11-23")
	return src
}

// A pull that brings a note shows that note alone on stderr after the run. A
// first clone and a run with no new commit show none.
func TestUp_ShowsNotesAPullBrings(t *testing.T) {
	branchSourceAfterPull(t)

	checkHint(t, runOK(t, "up"), wantHint(t, "harvest-removed"))

	if res := runOK(t, "up"); hasHint(res) {
		t.Errorf("a run with no new commit showed a hint:\n%s", res.stderr)
	}
}

// When the notes folder arrives in one commit, the notes dated before the old
// head's commit date stay hidden.
func TestUp_HidesNotesOlderThanTheOldHead(t *testing.T) {
	repo := newHintHome(t)
	src := newNoteSource(t)
	src.commit("2026-11-24")
	writeSourceConfig(t, repo, src.dir, "main")
	runOK(t, "up")
	src.addNotes(allNoteIDs...)
	src.commit("2026-11-25")

	checkHint(t, runOK(t, "up"), wantHint(t, "brain-ask-removed"))
}

// A changed pin moves the source at config load, so every command that loads
// the config for real shows the notes between the two pins.
func TestCommands_ShowNotesAfterThePinMoves(t *testing.T) {
	for _, args := range [][]string{{"apply"}, {"up", "--no-sync"}, {"sync"}, {"clean"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			repo := newHintHome(t)
			src := newNoteSource(t)
			src.addNotes("ralph-state-files-follow-config", "srtspec-srt-run-moves")
			pinA := src.commit("2026-11-14")
			src.addNotes("belt-main-checkout-guard", "harvest-removed")
			pinB := src.commit("2026-11-23")
			writeSourceConfig(t, repo, src.dir, pinA)
			runOK(t, "apply")
			writeSourceConfig(t, repo, src.dir, pinB)

			res := runOK(t, args...)

			checkHint(t, res, wantHint(t, "harvest-removed", "belt-main-checkout-guard"))
		})
	}
}

// Under -o json the notes go into the report and no hint text is printed.
func TestUp_OutputJSONCarriesUpgradeNotes(t *testing.T) {
	branchSourceAfterPull(t)

	res := runOK(t, "up", "-o", "json")

	var doc struct {
		UpgradeNotes []struct {
			Source string           `json:"source"`
			Notes  []map[string]any `json:"notes"`
		} `json:"upgrade_notes"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &doc); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\n%s", err, res.stdout)
	}
	if len(doc.UpgradeNotes) != 1 || doc.UpgradeNotes[0].Source != "moon" ||
		len(doc.UpgradeNotes[0].Notes) != 1 {
		t.Fatalf("upgrade_notes = %+v, want one note from moon", doc.UpgradeNotes)
	}
	note := doc.UpgradeNotes[0].Notes[0]
	if note["id"] != "harvest-removed" {
		t.Errorf("note id = %v, want harvest-removed", note["id"])
	}
	keys := []string{"id", "date", "components", "since", "title", "change", "run", "verify"}
	got := make([]string, 0, len(note))
	for k := range note {
		got = append(got, k)
	}
	slices.Sort(got)
	slices.Sort(keys)
	if !slices.Equal(got, keys) {
		t.Errorf("note keys = %v, want %v", got, keys)
	}
	if strings.Contains(res.stderr, hintMarker) {
		t.Errorf("stderr carries hint text under -o json:\n%s", res.stderr)
	}
}

// A dry run moves no source, so it shows no notes, and the next real run
// still shows them.
func TestUp_DryRunShowsNoNotes(t *testing.T) {
	branchSourceAfterPull(t)

	if res := runOK(t, "up", "--dry-run"); hasHint(res) {
		t.Errorf("a dry run showed a hint:\nstdout: %s\nstderr: %s", res.stdout, res.stderr)
	}

	checkHint(t, runOK(t, "up"), wantHint(t, "harvest-removed"))
}

// Notes that do not parse give one warning line that names the source, no
// hint, and an exit code of zero.
func TestUp_BrokenNotesWarnOnceAndExitZero(t *testing.T) {
	repo := newHintHome(t)
	src := newNoteSource(t)
	src.commit("2026-11-14")
	writeSourceConfig(t, repo, src.dir, "main")
	runOK(t, "up")
	for _, id := range []string{"harvest-removed", "brain-ask-removed"} {
		src.addNotes(id)
		// A key the note form does not know stops the file from parsing.
		writeRepoFile(t, src.notePath(id), readTestFile(t, src.notePath(id))+"extra: 1\n")
	}
	src.commit("2026-11-25")

	res := runOK(t, "up")

	var warnings []string
	for line := range strings.SplitSeq(res.stderr, "\n") {
		if strings.Contains(line, "upgrade notes could not be read") {
			warnings = append(warnings, line)
		}
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "recipe source 'moon'") {
		t.Errorf("warning lines = %q, want one that names moon\nstderr: %s", warnings, res.stderr)
	}
	if hasHint(res) {
		t.Errorf("a source with broken notes showed a hint:\n%s", res.stderr)
	}
}

func TestMovedSourceNotes(t *testing.T) {
	src := newNoteSource(t)
	bare := src.commit("2026-11-14")
	src.addNotes("ralph-state-files-follow-config", "srtspec-srt-run-moves")
	withTwo := src.commit("2026-11-15")
	src.addNotes("harvest-new-tool", "harvest-removed")
	head := src.commit("2026-11-23")

	tests := []struct {
		name    string
		oldHead string
		want    []string
		wantErr bool
	}{
		{
			name:    "folder arrives: notes from the old head's date on",
			oldHead: bare,
			want:    []string{"harvest-removed", "harvest-new-tool", "srtspec-srt-run-moves"},
		},
		{
			name:    "notes the old head had stay out",
			oldHead: withTwo,
			want:    []string{"harvest-removed", "harvest-new-tool"},
		},
		{name: "same commit brings nothing", oldHead: head},
		{name: "unknown old head", oldHead: strings.Repeat("0", 40), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			move := config.SourceMove{
				Name:    "moon",
				Dir:     src.dir,
				OldHead: tt.oldHead,
				NewHead: head,
			}

			notes, err := movedSourceNotes(move)

			if (err != nil) != tt.wantErr {
				t.Fatalf("movedSourceNotes() error = %v, wantErr %v", err, tt.wantErr)
			}
			var ids []string
			for _, n := range notes {
				ids = append(ids, n.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("ids = %v, want %v", ids, tt.want)
			}
		})
	}
}

func TestMovedSourceNotes_NoFolderGivesNone(t *testing.T) {
	src := newNoteSource(t)
	first := src.commit("2026-11-14")
	writeRepoFile(t, filepath.Join(src.dir, "README.md"), "moon")
	head := src.commit("2026-11-15")

	notes, err := movedSourceNotes(
		config.SourceMove{Name: "moon", Dir: src.dir, OldHead: first, NewHead: head},
	)
	if err != nil || notes != nil {
		t.Errorf("movedSourceNotes() = %v, %v, want no notes and no error", notes, err)
	}
}

func TestMergeMoves(t *testing.T) {
	moves := []config.SourceMove{
		{Name: "moon", Dir: "/m", OldHead: "a", NewHead: "b"},
		{Name: "sun", Dir: "/s", OldHead: "x", NewHead: "y"},
		{Name: "moon", Dir: "/m", OldHead: "b", NewHead: "c"},
		{Name: "sun", Dir: "/s", OldHead: "y", NewHead: "x"},
	}
	want := []config.SourceMove{{Name: "moon", Dir: "/m", OldHead: "a", NewHead: "c"}}

	if got := mergeMoves(moves); !slices.Equal(got, want) {
		t.Errorf("mergeMoves() = %+v, want %+v", got, want)
	}
}
