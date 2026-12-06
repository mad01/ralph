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
// know, an empty file and a file with a second YAML document. Parse checks the
// YAML only; Check judges the values.
func Parse(name string, data []byte) (Note, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var n Note
	if err := dec.Decode(&n); err != nil {
		if errors.Is(err, io.EOF) {
			return Note{}, fmt.Errorf("%w: %s", ErrEmpty, name)
		}
		return Note{}, fmt.Errorf("upgradenotes: %s: %w", name, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return Note{}, fmt.Errorf("%w: %s", ErrSecondDocument, name)
	}
	n.File = name
	return n, nil
}

// Load parses every *.yaml file at the top level of fsys and returns the notes
// sorted by file name. It skips directories and files with another extension.
// When a file fails to read or parse, Load returns no notes and an error that
// joins one error per failed file.
func Load(fsys fs.FS) ([]Note, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("upgradenotes: reading notes: %w", err)
	}
	var (
		notes []Note
		errs  []error
	)
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != noteExt {
			continue
		}
		n, err := loadFile(fsys, entry.Name())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		notes = append(notes, n)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return notes, nil
}

func loadFile(fsys fs.FS, name string) (Note, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Note{}, fmt.Errorf("upgradenotes: %w", err)
	}
	return Parse(name, data)
}
