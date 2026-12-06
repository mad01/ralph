package upgradenotes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	pullRequest = regexp.MustCompile(`#\d+`)
)

// Problem is one place where a note departs from the form, as Check finds
// it, or a note file LoadLenient skipped.
type Problem struct {
	File    string
	Message string
}

// String returns the problem as "file: message".
func (p Problem) String() string {
	if p.File == "" {
		return p.Message
	}
	return p.File + ": " + p.Message
}

// CheckOptions holds what Check needs beyond the notes.
type CheckOptions struct {
	// Components are the component names that can be released. A since item
	// that names another component is a problem. Empty accepts any name.
	Components []string
}

// Check returns one Problem per fault in notes, in note order. It returns nil
// when every note follows the form.
func Check(notes []Note, opts CheckOptions) []Problem {
	var problems []Problem
	firstFile := make(map[string]string, len(notes))
	for _, n := range notes {
		for _, msg := range checkNote(n, opts.Components) {
			problems = append(problems, Problem{File: n.File, Message: msg})
		}
		if n.ID == "" {
			continue
		}
		if first, seen := firstFile[n.ID]; seen {
			msg := fmt.Sprintf("id %q is also the id of %s; give each note its own id", n.ID, first)
			problems = append(problems, Problem{File: n.File, Message: msg})
			continue
		}
		firstFile[n.ID] = n.File
	}
	return problems
}

// checkNote returns the faults of one note on its own.
func checkNote(n Note, components []string) []string {
	var msgs []string
	for _, rule := range []func(Note) []string{checkID, checkDate, checkComponents, checkText} {
		msgs = append(msgs, rule(n)...)
	}
	return append(msgs, checkSince(n.Since, components)...)
}

func checkID(n Note) []string {
	if n.ID == "" {
		return []string{"id is missing; set it to the file name without .yaml"}
	}
	var msgs []string
	if !idPattern.MatchString(n.ID) {
		msgs = append(msgs, fmt.Sprintf(
			"id %q must use only lowercase letters, digits and dashes, and start with a letter or digit",
			n.ID,
		))
	}
	if want := strings.TrimSuffix(path.Base(n.File), noteExt); n.ID != want {
		msgs = append(msgs, fmt.Sprintf(
			"id %q differs from the file name; rename the file to %s%s or set id to %q",
			n.ID, n.ID, noteExt, want))
	}
	return msgs
}

func checkDate(n Note) []string {
	if n.Date == "" {
		return []string{"date is missing; write the day the change landed as YYYY-MM-DD"}
	}
	if _, err := time.Parse(time.DateOnly, n.Date); err != nil {
		return []string{fmt.Sprintf("date %q is not a real date in the form YYYY-MM-DD", n.Date)}
	}
	return nil
}

func checkComponents(n Note) []string {
	if len(n.Components) == 0 {
		return []string{"components is missing; list the components the change touches"}
	}
	var msgs []string
	for i, c := range n.Components {
		if strings.TrimSpace(c) == "" {
			msgs = append(msgs, fmt.Sprintf("components item %d is empty; name a component", i+1))
		}
	}
	return msgs
}

// checkText checks the four text fields, and that change names a pull request.
// A control character in a text field is a fault: a terminal can act on it
// when the text is printed.
func checkText(n Note) []string {
	fields := []struct{ name, text string }{
		{"title", n.Title}, {"change", n.Change}, {"run", n.Run}, {"verify", n.Verify},
	}
	var msgs []string
	for _, f := range fields {
		switch {
		case strings.TrimSpace(f.text) == "":
			msgs = append(msgs, f.name+" is missing or empty")
		case strings.ContainsFunc(f.text, isControl):
			msgs = append(msgs, f.name+
				" holds a control character; use only printable text, newlines and tabs")
		}
	}
	if strings.TrimSpace(n.Change) != "" && !pullRequest.MatchString(n.Change) {
		msgs = append(msgs, "change must name the pull request, such as #69")
	}
	return msgs
}

func checkSince(since, components []string) []string {
	if len(since) == 0 {
		return []string{
			`since is missing; list "<component> X.Y.Z", "<component> unreleased" or "main only"`,
		}
	}
	var msgs []string
	for _, item := range since {
		if msg := checkSinceItem(item, components); msg != "" {
			msgs = append(msgs, msg)
		}
	}
	return msgs
}

// checkSinceItem returns the fault of one since item, or "" when it has none.
func checkSinceItem(item string, components []string) string {
	entry, ok := parseSince(item)
	if !ok {
		return fmt.Sprintf(
			`since item %q must be "<component> X.Y.Z", "<component> unreleased" or "main only"`,
			item)
	}
	if entry.state == sinceMainOnly || len(components) == 0 ||
		slices.Contains(components, entry.component) {
		return ""
	}
	return fmt.Sprintf("since item %q names component %q, which is not one of: %s",
		item, entry.component, strings.Join(components, ", "))
}
