package upgradenotes

import (
	"fmt"
	"strings"
	"unicode"
)

// hintIndent is the indent of a label in Hint; the text under it takes two.
const hintIndent = "  "

// Hint returns plain text for a terminal about notes an update of source
// brought. The first line names source and the number of notes. Each note
// follows after a blank line: its date, components and title, then its
// Change, Run and Verify text, each under its label and indented, so a
// command copies as one clean line. The note text is kept as written, except
// that Printable replaces each control character.
//
// The notes keep the order given; Added returns them newest first. Hint adds
// no colour and no markdown of its own, and returns "" for no notes.
func Hint(source string, notes []Note) string {
	return List(fmt.Sprintf("%s from %s:", noteCount(len(notes)), source), notes)
}

// List returns plain text for a terminal that lists notes under title: title
// on the first line, then each note after a blank line in the form Hint uses.
// The text passes through Printable. The notes keep the order given. List
// returns "" for no notes.
func List(title string, notes []Note) string {
	if len(notes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(title + "\n")
	for _, n := range notes {
		b.WriteString("\n")
		writeHintNote(&b, n)
	}
	return Printable(b.String())
}

// Printable returns s with each control character other than newline and tab
// replaced by '?': the C0 range, DEL and the C1 range. A note file can come
// from a repo the reader does not control, and a terminal acts on such a
// character, for example to set the clipboard. Bytes that are not UTF-8 come
// back as U+FFFD.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if isControl(r) {
			return '?'
		}
		return r
	}, s)
}

// isControl reports whether r is a control character other than newline and
// tab.
func isControl(r rune) bool {
	return r != '\n' && r != '\t' && unicode.IsControl(r)
}

// noteCount returns "1 new upgrade note" or "<n> new upgrade notes".
func noteCount(n int) string {
	if n == 1 {
		return "1 new upgrade note"
	}
	return fmt.Sprintf("%d new upgrade notes", n)
}

func writeHintNote(b *strings.Builder, n Note) {
	b.WriteString(heading(n) + "\n")
	writeHintField(b, "Change", n.Change)
	writeHintField(b, "Run", n.Run)
	writeHintField(b, "Verify", n.Verify)
}

// writeHintField writes label on a line of its own, then each line of text
// indented below it. A blank line stays blank, with no trailing spaces.
func writeHintField(b *strings.Builder, label, text string) {
	b.WriteString(hintIndent + label + ":\n")
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		if strings.TrimSpace(line) != "" {
			b.WriteString(hintIndent + hintIndent + line)
		}
		b.WriteString("\n")
	}
}
