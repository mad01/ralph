package commands

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/internal/gitutil"
	"github.com/mad01/ralph/internal/report"
	"github.com/mad01/ralph/upgradenotes"
)

// collectUpgradeNotes finds the upgrade notes each moved recipe source brought
// and keeps them in rpt for the end of the run. A source whose notes cannot be
// read gets one warning line on stderr and no notes: hints never fail a run
// and never change its exit code.
func collectUpgradeNotes(rpt *report.Report, moves []config.SourceMove) {
	for _, move := range mergeMoves(moves) {
		notes, err := movedSourceNotes(move)
		if err != nil {
			fmt.Fprintln(os.Stderr, color.YellowString(
				"Warning: recipe source '%s' moved, but its upgrade notes could not be read: %s",
				move.Name, strings.ReplaceAll(err.Error(), "\n", "; "),
			))
			continue
		}
		if len(notes) > 0 {
			rpt.UpgradeNotes = append(rpt.UpgradeNotes,
				report.SourceNotes{Source: move.Name, Notes: notes})
		}
	}
}

// mergeMoves folds the moves of one source into one, from its first old head
// to its last new head, in the order the sources first moved. A source can
// move twice in a run: at load to a changed pin, then in the pull. The notes
// after a move are read from the checkout as it is now, so two moves read
// apart would list the notes of the second move twice. A source back at its
// first old head did not move.
func mergeMoves(moves []config.SourceMove) []config.SourceMove {
	var merged []config.SourceMove
	at := map[string]int{}
	for _, m := range moves {
		i, seen := at[m.Name]
		if !seen {
			at[m.Name] = len(merged)
			merged = append(merged, m)
			continue
		}
		merged[i].Dir, merged[i].NewHead = m.Dir, m.NewHead
	}
	kept := merged[:0]
	for _, m := range merged {
		if m.OldHead != m.NewHead {
			kept = append(kept, m)
		}
	}
	return kept
}

// movedSourceNotes returns the upgrade notes move brought to its checkout:
// the notes in the notes folder now whose id the folder did not hold at
// OldHead and whose date is on or after OldHead's commit date. The date rule
// keeps notes converted from an older page out when the folder first appears.
// A checkout with no notes folder gives no notes.
func movedSourceNotes(move config.SourceMove) ([]upgradenotes.Note, error) {
	dir := filepath.Join(move.Dir, upgradenotes.DefaultDir)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	after, err := upgradenotes.Load(os.DirFS(dir))
	if err != nil {
		return nil, err
	}
	before, err := noteIDsAt(move.Dir, move.OldHead)
	if err != nil {
		return nil, err
	}
	cutoff, err := gitutil.CommitDate(move.Dir, move.OldHead)
	if err != nil {
		return nil, err
	}
	return upgradenotes.Added(before, after, cutoff)
}

// noteIDsAt returns the ids of the note files the notes folder of the
// checkout in dir held at commit: the *.yaml file names without .yaml.
func noteIDsAt(dir, commit string) ([]string, error) {
	names, err := gitutil.FileNamesAt(dir, commit, upgradenotes.DefaultDir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, name := range names {
		if path.Ext(name) == ".yaml" {
			ids = append(ids, strings.TrimSuffix(name, ".yaml"))
		}
	}
	return ids, nil
}

// printUpgradeHints prints the hint for each source in notes to w, each after
// a blank line. It prints nothing for no notes.
func printUpgradeHints(w io.Writer, notes []report.SourceNotes) {
	for _, sn := range notes {
		fmt.Fprint(w, "\n"+upgradenotes.Hint(sn.Source, sn.Notes))
	}
}
