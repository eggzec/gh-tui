package search

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/fileview"
	"github.com/eggzec/gh-tui/internal/tui/ui"
)

// WithCodeReader gives the preview of a code hit the whole file, read lazily
// like the other previews.
func WithCodeReader(r fileview.Reader) Option {
	return func(s *Section) { s.codeReader = r }
}

// codeBody returns the preview of a code hit: its fragments at once, then the
// whole file once read, at its first line that holds the query, or why the
// file is not shown.
func (s *Section) codeBody(h core.CodeHit) previewBody {
	b := previewBody{key: fileview.FileKey(h) + " " + s.text, name: h.Path, find: queryTerms(s.text)}
	own := func() string { return codeText(h) }
	b.text = own
	if s.codeReader == nil || s.codeReader(h) == nil {
		return b
	}
	e, ok := s.extras[fileview.FileKey(h)]
	switch {
	case !ok:
		b.key += " loading"
		b.text = func() string { return own() + "\nLoading more" + s.icons.Ellipsis + "\n" }
	case errors.Is(e.err, core.ErrTooLarge):
		b.key += " large"
		b.text, b.find = nil, nil
		b.message = ui.TooLargeText(h.Path, e.err)
	case errors.Is(e.err, fileview.ErrBinary):
		b.key += " binary"
		b.text, b.find = nil, nil
		b.message = "Binary file, not shown"
	case e.err != nil:
		b.key += " failed"
		b.text = func() string { return own() + "\nCould not load the file: " + e.err.Error() + "\n" }
	default:
		b.key += " loaded"
		b.text = func() string { return e.text }
		b.line = firstMatchLine(e.text, s.text)
	}
	return b
}

// firstMatchLine returns the number of the first line of text that holds query,
// ignoring case, or 1 if none does.
func firstMatchLine(text, query string) int {
	if query == "" {
		return 1
	}
	query = strings.ToLower(query)
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(strings.ToLower(line), query) {
			return i + 1
		}
	}
	return 1
}

// readCode returns the read of the file of h, unless it needs none or was
// read or is being read.
func (s *Section) readCode(h core.CodeHit) tea.Cmd {
	if s.codeReader == nil {
		return nil
	}
	return s.begin(fileview.FileKey(h), s.codeReader(h))
}
