package upgradenotes

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Fill writes a release into the bytes of one note file. It replaces the since
// item "<component> unreleased" with "<component> X.Y.Z" and reports whether
// it changed anything. Every other byte stays as it was: comments, key order,
// quoting, and the same text in another field. release may carry a leading v,
// as a release tag does. A file with no such item comes back unchanged with
// false. The caller reads and writes the file.
//
// Fill edits an item written plain, single-quoted or double-quoted on one
// line, in flow or block form. It returns an error for an item it cannot edit
// that way, ErrVersion for a release that is not a version, and
// ErrNoComponent for an empty component.
func Fill(data []byte, component, release string) ([]byte, bool, error) {
	if component == "" {
		return nil, false, ErrNoComponent
	}
	v, ok := parseVersionArg(release)
	if !ok {
		return nil, false, fmt.Errorf("%w: release %q", ErrVersion, release)
	}
	offsets, err := unreleasedOffsets(data, component)
	if err != nil {
		return nil, false, err
	}
	if len(offsets) == 0 {
		return data, false, nil
	}
	return splice(data, offsets, len(unreleased), v.String()), true, nil
}

// unreleasedOffsets returns the byte offset of the word unreleased in each
// since item "<component> unreleased" in data, in file order.
func unreleasedOffsets(data []byte, component string) ([]int, error) {
	items, err := sinceItems(data)
	if err != nil {
		return nil, err
	}
	want := component + " " + unreleased
	var offsets []int
	for _, item := range items {
		if item.Kind != yaml.ScalarNode || item.Value != want {
			continue
		}
		off, err := wordOffset(data, item, component)
		if err != nil {
			return nil, err
		}
		offsets = append(offsets, off)
	}
	return offsets, nil
}

// sinceItems returns the item nodes of the top-level since list in data, or
// nil when data has no such list.
func sinceItems(data []byte) ([]*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("upgradenotes: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Value == "since" && value.Kind == yaml.SequenceNode {
			return value.Content, nil
		}
	}
	return nil, nil
}

// wordOffset returns the byte offset of the word unreleased in the raw text
// of item, whose value is "<component> unreleased". It fails when the raw text
// is not the value written plain or in quotes, such as with an escape or a
// block scalar, since a splice there could break the file.
func wordOffset(data []byte, item *yaml.Node, component string) (int, error) {
	start, ok := byteOffset(data, item.Line, item.Column)
	quote := quoteOf(item.Style)
	raw := quote + item.Value + quote
	if !ok || !bytes.HasPrefix(data[start:], []byte(raw)) {
		return 0, fmt.Errorf(
			"upgradenotes: line %d: Fill cannot edit since item %q; write it plain or in quotes on one line",
			item.Line,
			item.Value,
		)
	}
	return start + len(quote) + len(component) + len(" "), nil
}

// quoteOf returns the quote character a scalar of the given style starts with.
func quoteOf(style yaml.Style) string {
	switch {
	case style&yaml.SingleQuotedStyle != 0:
		return "'"
	case style&yaml.DoubleQuotedStyle != 0:
		return `"`
	default:
		return ""
	}
}

// byteOffset turns a yaml.Node position, a 1-based line and a 1-based column
// counted in characters, into a byte offset in data. It reports false for a
// position past the end of its line or of data.
func byteOffset(data []byte, line, column int) (int, bool) {
	off := 0
	for range line - 1 {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 {
			return 0, false
		}
		off += i + 1
	}
	for range column - 1 {
		if off >= len(data) || data[off] == '\n' {
			return 0, false
		}
		_, size := utf8.DecodeRune(data[off:])
		off += size
	}
	return off, true
}

// splice returns data with the n bytes at each offset replaced by text. The
// offsets are ascending and n bytes apart at least.
func splice(data []byte, offsets []int, n int, text string) []byte {
	out := make([]byte, 0, len(data)+len(offsets)*(len(text)-n))
	prev := 0
	for _, off := range offsets {
		out = append(out, data[prev:off]...)
		out = append(out, text...)
		prev = off + n
	}
	return append(out, data[prev:]...)
}
