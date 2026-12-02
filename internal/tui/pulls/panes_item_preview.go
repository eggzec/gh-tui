package pulls

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/itempreview"
	"github.com/eggzec/gh-tui/pkg/bubbles/panes"
)

// itemPreview is the pager that shows the preview of the hovered row of the
// Development and Involved panes: an item read by the store, or a text.
type itemPreview struct {
	store *itempreview.Store
	pager *itempreview.Pager
	// text is what the pager shows in place of an item, under textName.
	textName, text string
}

// newItemPreview makes the pager of the modal. Without a service the store
// reads nothing, and only the texts show.
func (m *panesModal) newItemPreview(ctx context.Context, s *Section) {
	opts := append([]itempreview.Option{itempreview.WithContext(ctx)}, s.previewOpts...)
	if s.dev != nil {
		opts = append(opts, itempreview.WithReader(itempreview.ServiceReader(s.dev)))
	}
	store := itempreview.New(opts...)
	m.pv = &itemPreview{store: store, pager: itempreview.NewPager(store, s.rawKeys, ctxPreview, itempreview.WithStyles(m.theme, m.icons))}
}

// showText draws text, under name, in the pager in place of an item.
func (m *panesModal) showText(b panes.Box, name, text string) string {
	p := m.pv
	if p.textName != name || p.text != text {
		p.textName, p.text = name, text
		p.pager.ShowText(name, text)
	}
	in := b.Rect.Inner()
	return p.pager.Draw(in.W, in.H)
}

func (m *panesModal) previewOptions(b panes.Box) itempreview.Options {
	return itempreview.Options{Repo: m.repo, Styles: m.dev.styles, Now: m.clock(), Width: b.Rect.Inner().W}
}

// updatePreview takes what the reads of the previews bring.
func (m *panesModal) updatePreview(msg tea.Msg) (tea.Cmd, bool) {
	p := m.pv
	if p == nil {
		return nil, false
	}
	switch {
	case p.store.Handles(msg):
		return tea.Batch(p.store.Update(msg), p.pager.Sync()), true
	case p.pager.Handles(msg):
		return p.pager.Update(msg), true
	}
	return nil, false
}

// previewPager is the pager of the preview of the focused pane, when the pane
// has a preview beside its list that the pager draws.
func (m *panesModal) previewPager(l panes.Layout) (*itempreview.Pager, bool) {
	if m.pv == nil {
		return nil, false
	}
	p := m.ctl.Nav.Focus()
	if p != paneDevelopment && p != paneInvolved {
		return nil, false
	}
	if _, ok := l.Box(p, panes.Preview); !ok {
		return nil, false
	}
	return m.pv.pager, true
}

// pressPreview gives msg to the pager of the focused preview, which takes its
// own keys before the host's.
func (m *panesModal) pressPreview(l panes.Layout, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	pg, ok := m.previewPager(l)
	if !ok || !m.ctl.Nav.InPreview(l) {
		return nil, false
	}
	if !pg.Capturing() && !pg.Wants(msg) {
		return nil, false
	}
	pg.Focus(true)
	return pg.Press(msg), true
}

// seedPreview shows the item of a row in the pager, and returns the read of
// what it still lacks.
func (m *panesModal) seedPreview(t core.Target, ref core.Reference, b panes.Box) tea.Cmd {
	ref.Target = t
	m.pv.store.Seed(core.ItemFromReference(ref))
	return m.pv.pager.Show(t, m.previewOptions(b))
}
