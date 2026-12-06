package commands

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fatih/color"
	"github.com/mad01/ralph/internal/config"
	"github.com/mad01/ralph/internal/gitutil"
	"github.com/mad01/ralph/internal/report"
	"github.com/mad01/ralph/upgradenotes"
)

// collectUpgradeNotes finds the upgrade notes each moved recipe source brought
// and keeps them in rpt for the end of the run. A source whose notes cannot be
// read gets one warning line on stderr and no notes. A note file this ralph
// cannot decode is skipped with one warning line for the source, and the
// other notes still show. Hints never fail a run and never change its exit
// code.
func collectUpgradeNotes(rpt *report.Report, moves []config.SourceMove) {
	for _, move := range mergeMoves(moves) {
		notes, skipped, err := movedSourceNotes(move)
		if err != nil {
			warnNotes(
				"Warning: recipe source '%s' moved, but its upgrade notes could not be read: %s",
				move.Name,
				err.Error(),
			)
			continue
		}
		if len(skipped) > 0 {
			warnNotes(
				"Warning: recipe source '%s' moved; skipped upgrade note files this ralph cannot read: %s",
				move.Name,
				skippedFiles(skipped),
			)
		}
		if len(notes) > 0 {
			rpt.UpgradeNotes = append(rpt.UpgradeNotes,
				report.SourceNotes{Source: move.Name, Notes: notes})
		}
	}
}

// warnNotes prints one yellow warning line on stderr. The text after the
// source name can come from the source's files, so it is made one line and
// printable first.
func warnNotes(format, source, detail string) {
	detail = upgradenotes.Printable(strings.Join(strings.Fields(detail), " "))
	fmt.Fprintln(os.Stderr, color.YellowString(format, source, detail))
}

// skippedFiles lists the skipped note files as "a.yaml (why); b.yaml (why)".
func skippedFiles(skipped []upgradenotes.Problem) string {
	parts := make([]string, 0, len(skipped))
	for _, p := range skipped {
		parts = append(parts, p.File+" ("+p.Message+")")
	}
	return strings.Join(parts, "; ")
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
// the notes in the notes folder now whose file the folder did not hold at
// OldHead. The file name is the identity, since hints run no Check. When the
// folder held no note files at OldHead, the notes must also be dated on or
// after OldHead's commit date, which keeps notes converted from an older
// page out the day the folder first appears. skipped names the note files
// that could not be decoded; the other notes still count. A checkout with no
// notes folder gives no notes.
func movedSourceNotes(move config.SourceMove) ([]upgradenotes.Note, []upgradenotes.Problem, error) {
	dir := filepath.Join(move.Dir, upgradenotes.DefaultDir)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	after, skipped, err := upgradenotes.LoadLenient(os.DirFS(dir))
	if err != nil {
		return nil, nil, err
	}
	before, err := noteFilesAt(move.Dir, move.OldHead)
	if err != nil {
		return nil, nil, err
	}
	cutoff, err := firstNotesCutoff(move, before)
	if err != nil {
		return nil, nil, err
	}
	notes, err := upgradenotes.Added(before, after, cutoff)
	if err != nil {
		return nil, nil, err
	}
	return notes, skipped, nil
}

// firstNotesCutoff returns the cutoff for Added: OldHead's commit date when
// the notes folder held no note files at OldHead, else "" so that any new
// note file counts, whatever its date.
func firstNotesCutoff(move config.SourceMove, before []string) (string, error) {
	if len(before) > 0 {
		return "", nil
	}
	return gitutil.CommitDate(move.Dir, move.OldHead)
}

// noteFilesAt returns the names of the note files the notes folder of the
// checkout in dir held at commit.
func noteFilesAt(dir, commit string) ([]string, error) {
	names, err := gitutil.FileNamesAt(dir, commit, upgradenotes.DefaultDir)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(name string) bool {
		return !upgradenotes.IsNoteFile(name)
	}), nil
}

// printUpgradeHints prints the hint for each source in notes to w, each after
// a blank line. It prints nothing for no notes.
func printUpgradeHints(w io.Writer, notes []report.SourceNotes) {
	for _, sn := range notes {
		fmt.Fprint(w, "\n"+upgradenotes.Hint(sn.Source, sn.Notes))
	}
}
