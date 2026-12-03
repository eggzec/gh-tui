// Package fileview holds what the code previews share: how the content of a
// file shows in a pager, and how a file is read for one.
package fileview

import (
	"errors"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
	"github.com/eggzec/gh-tui/pkg/termtext"
)

// Markdown reports whether the file at name is markdown, which the
// previews show rendered: a .md or .markdown file, or a README without
// an extension, as GitHub renders them.
func Markdown(name string) bool {
	base := strings.ToLower(path.Base(name))
	switch path.Ext(base) {
	case ".md", ".markdown":
		return true
	case "":
		return base == "readme"
	}
	return false
}

// Fill puts the content of the file of e in pg, or why it isn't shown,
// in the words of ic. A markdown file shows rendered by md, unless md is
// nil. It reports whether it put the content, and returns the command that
// highlights it.
func Fill(pg *pager.Model, e core.TreeEntry, b core.Blob, err error, ic ui.Icons, md func(path, src string) pager.Render) (tea.Cmd, bool) {
	name := e.Path
	switch {
	case errors.Is(err, core.ErrTooLarge):
		pg.SetMessage(name, ui.TooLargeText(name, err))
	case err != nil:
		pg.SetError(name, err)
	case b.Binary:
		pg.SetMessage(name, "Binary file, not shown")
	case e.Symlink():
		// The blob of a link holds its target.
		pg.SetMessage(name, "Symbolic link "+ic.Arrow+" "+string(b.Content))
	case md != nil && Markdown(e.Path):
		// Decoded as the pager decodes text, such as a README in Latin-1.
		pg.SetRendered(name, string(b.Content), md(e.Path, termtext.Decode(string(b.Content))))
		return nil, true
	default:
		return pg.SetContent(name, string(b.Content)), true
	}
	return nil, false
}
