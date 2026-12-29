// Package agentdoc renders the operating doc `ralph docs` prints.
package agentdoc

import (
	"fmt"
	"strings"
	"text/template"
)

// Facts holds the values the operating doc's placeholders name.
type Facts struct {
	Bin        string // installed binary name
	ConfigPath string // default config file, with a leading ~
	StateDir   string // default state directory, with a leading ~
}

// Render executes the operating doc (text/template source) with f. A
// placeholder that names no Facts field is an error, so a typo fails tests
// instead of reaching readers.
func Render(doc string, f Facts) (string, error) {
	tmpl, err := template.New("operating").Parse(doc)
	if err != nil {
		return "", fmt.Errorf("parse operating doc: %w", err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, f); err != nil {
		return "", fmt.Errorf("render operating doc: %w", err)
	}
	return b.String(), nil
}
