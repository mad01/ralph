// Package upgradenotes reads upgrade notes and checks them against the note
// form. An upgrade note tells a user what to run after an update. Each note is
// one YAML file named <id>.yaml, with the fields of Note.
//
// The package reads bytes and an fs.FS and returns values. It opens no path
// and runs no command, and it imports only the standard library and
// gopkg.in/yaml.v3, so other modules can import it without pulling in more.
package upgradenotes

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// noteExt is the file extension of a note file.
const noteExt = ".yaml"

// Errors Parse returns for a file that holds no note or more than one.
var (
	ErrEmpty          = errors.New("upgradenotes: file holds no YAML document")
	ErrSecondDocument = errors.New("upgradenotes: file holds more than one YAML document")
)

// Note is one upgrade note: what changed, what the user runs, and how they see
// that it worked.
type Note struct {
	// ID names the note. It equals the file name without .yaml.
	ID string `yaml:"id"`
	// Date is the day the change landed, as YYYY-MM-DD.
	Date string `yaml:"date"`
	// Components are the components the change touches.
	Components []string `yaml:"components"`
	// Since lists the first release that carries the change, one item per
	// component: "<component> X.Y.Z", "<component> unreleased" or "main only".
	Since  []string `yaml:"since"`
	Title  string   `yaml:"title"`
	Change string   `yaml:"change"`
	Run    string   `yaml:"run"`
	Verify string   `yaml:"verify"`

	// File is the name of the file the note came from. It is not part of the
	// YAML.
	File string `yaml:"-"`
}

// Parse decodes the note file name holds. It rejects a key Note does not
// know, an empty file and a file with a second YAML document that holds a
// value. An empty document after the note, such as a trailing "---", is
// accepted. Parse checks the YAML only; Check judges the values.
func Parse(name string, data []byte) (Note, error) {
	n, err := decode(data, true)
	if err != nil {
		return Note{}, nameError(name, err)
	}
	n.File = name
	return n, nil
}

// nameError adds the file name to an error from decode or from reading the
// file.
func nameError(name string, err error) error {
	if errors.Is(err, ErrEmpty) || errors.Is(err, ErrSecondDocument) {
		return fmt.Errorf("%w: %s", err, name)
	}
	return fmt.Errorf("upgradenotes: %s: %w", name, err)
}

// decode decodes one note file. With strict set, a key Note does not know is
// an error; without it, the key is ignored. The error does not name the file.
func decode(data []byte, strict bool) (Note, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(strict)

	var n Note
	if err := dec.Decode(&n); err != nil {
		if errors.Is(err, io.EOF) {
			return Note{}, ErrEmpty
		}
		return Note{}, err
	}
	if err := checkRest(dec); err != nil {
		return Note{}, err
	}
	return n, nil
}

// checkRest reads the YAML documents after the note. An empty document is
// accepted, a document that holds a value is ErrSecondDocument, and YAML that
// does not parse returns its error.
func checkRest(dec *yaml.Decoder) error {
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		case !isEmptyDocument(&doc):
			return ErrSecondDocument
		}
	}
}

// isEmptyDocument reports whether doc holds nothing: no node, or the null
// that yaml.v3 gives a document with nothing written in it.
func isEmptyDocument(doc *yaml.Node) bool {
	if len(doc.Content) == 0 {
		return true
	}
	if len(doc.Content) > 1 {
		return false
	}
	c := doc.Content[0]
	return c.Kind == yaml.ScalarNode && c.Tag == "!!null" && c.Value == ""
}

// IsNoteFile reports whether a file called name holds a note: whether name
// ends in .yaml. Load reads these files and no others.
func IsNoteFile(name string) bool {
	return path.Ext(name) == noteExt
}

// Load parses every note file at the top level of fsys and returns the notes
// sorted by file name. It skips directories and files IsNoteFile rejects.
// When a file fails to read or parse, Load returns no notes and an error that
// joins one error per failed file.
func Load(fsys fs.FS) ([]Note, error) {
	notes, failed, err := loadAll(fsys, true)
	if err != nil {
		return nil, err
	}
	if len(failed) > 0 {
		errs := make([]error, 0, len(failed))
		for _, f := range failed {
			errs = append(errs, nameError(f.name, f.cause))
		}
		return nil, errors.Join(errs...)
	}
	return notes, nil
}

// LoadLenient reads the note files of fsys as Load does, for a reader that
// shows notes and must not stop at one bad file, such as a hint after an
// update. It ignores a key Note does not know, so a note written for a newer
// form still loads, and it skips a file that still fails to read or parse.
//
// It also skips a file that holds no title and no run text, because a YAML
// file that is not a note decodes to that.
//
// It returns the notes that loaded, sorted by file name, and one Problem per
// skipped file, sorted by file name, whose Message says why. The error is non-nil only when fsys
// cannot be listed; then there are no notes and no problems.
func LoadLenient(fsys fs.FS) ([]Note, []Problem, error) {
	notes, failed, err := loadAll(fsys, false)
	if err != nil {
		return nil, nil, err
	}
	var skipped []Problem
	for _, f := range failed {
		reason := strings.TrimPrefix(f.cause.Error(), "upgradenotes: ")
		skipped = append(skipped, Problem{File: f.name, Message: reason})
	}
	kept := make([]Note, 0, len(notes))
	for _, n := range notes {
		if isBlank(n) {
			skipped = append(skipped, Problem{File: n.File, Message: blankNote})
			continue
		}
		kept = append(kept, n)
	}
	slices.SortFunc(skipped, func(a, b Problem) int { return strings.Compare(a.File, b.File) })
	return kept, skipped, nil
}

// blankNote is why LoadLenient skips a file that decodes to a note with
// nothing to show.
const blankNote = "file holds no title and no run text"

// isBlank reports whether n has nothing to show a reader. A YAML file that is
// not a note decodes to such a note once unknown keys are ignored.
func isBlank(n Note) bool {
	return strings.TrimSpace(n.Title) == "" && strings.TrimSpace(n.Run) == ""
}

// failedFile is a note file loadAll could not load, and why.
type failedFile struct {
	name  string
	cause error
}

// loadAll loads every note file at the top level of fsys, strict as Parse is
// or lenient as LoadLenient is, and returns the notes and the files that
// failed. The error is for a folder that cannot be listed.
func loadAll(fsys fs.FS, strict bool) ([]Note, []failedFile, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, nil, fmt.Errorf("upgradenotes: reading notes: %w", err)
	}
	var (
		notes  []Note
		failed []failedFile
	)
	for _, entry := range entries {
		if entry.IsDir() || !IsNoteFile(entry.Name()) {
			continue
		}
		n, err := loadFile(fsys, entry.Name(), strict)
		if err != nil {
			failed = append(failed, failedFile{name: entry.Name(), cause: err})
			continue
		}
		notes = append(notes, n)
	}
	return notes, failed, nil
}

// loadFile reads and decodes one note file. The error does not add the file
// name.
func loadFile(fsys fs.FS, name string, strict bool) (Note, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Note{}, err
	}
	n, err := decode(data, strict)
	if err != nil {
		return Note{}, err
	}
	n.File = name
	return n, nil
}
