package upgradenotes_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mad01/ralph/upgradenotes"
)

// TestRepoNotesFollowTheForm is the gate on ralph's own upgrade notes: a pull
// request that adds a malformed note to docs/upgrade-notes fails here. It
// checks the note files only; the page is generated at release time, so this
// test never compares it with the notes.
func TestRepoNotesFollowTheForm(t *testing.T) {
	dir := filepath.Join("..", upgradenotes.DefaultDir)
	notes, err := upgradenotes.Load(os.DirFS(dir))
	if err != nil {
		t.Fatalf("loading %s: %v", dir, err)
	}
	if len(notes) == 0 {
		t.Fatalf("%s holds no note files", dir)
	}
	opts := upgradenotes.CheckOptions{Components: []string{"ralph"}}
	for _, p := range upgradenotes.Check(notes, opts) {
		t.Errorf("%s/%s", dir, p)
	}
}
