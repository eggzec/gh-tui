package search

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/itempreview"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keyhelp"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

// previewContext is the key context of the preview's pager.
const previewContext = "search_preview"

// WithItemPreview sets the options of the store that reads the issues and
// pull requests the preview shows, such as its reader of the parts a hit does
// not hold.
func WithItemPreview(opts ...itempreview.Option) Option {
	return func(s *Section) { s.itemOpts = opts }
}

// newItemPreview builds the store and the pager that show an issue or a pull
// request hit, which read keys as the preview's context says.
func (s *Section) newItemPreview(keys config.Keymap) {
	opts := append([]itempreview.Option{itempreview.WithContext(s.ctx)}, s.itemOpts...)
	s.items = itempreview.New(opts...)
	s.item = itempreview.NewPager(s.items, keys, previewContext)
}

// isItem reports whether the preview of h is the shared item preview.
func isItem(h core.SearchHit) bool {
	return h.Kind == core.SearchIssues || h.Kind == core.SearchPulls
}

// itemOptions is what the item pager draws its header with.
func (s *Section) itemOptions() itempreview.Options {
	return itempreview.Options{Styles: s.devStyles, Now: s.now(), Width: s.pvW}
}

// syncItem shows the issue or pull request hit h in the item pager, and marks
// the terms of the query in it.
func (s *Section) syncItem(key string, h core.SearchHit) tea.Cmd {
	it := core.ItemFromHit(h)
	s.items.Seed(it)
	if s.itemOn && key == s.pvKey {
		// Only the width changed, which the header is drawn for.
		if s.pvW == s.shownW {
			return nil
		}
		s.shownW = s.pvW
		return s.item.Show(it.Target, s.itemOptions())
	}
	s.pvKey, s.shownW = key, s.pvW
	if !s.itemOn {
		s.itemOn = true
		s.pvFocus(s.focused && s.area == resultsArea && s.preview)
	}
	// The terms go first: a new item takes them as it is shown, and the same
	// item under a new query takes them at once.
	hl := s.item.SetHighlight(queryTerms(s.text)...)
	return tea.Batch(hl, s.item.Show(it.Target, s.itemOptions()))
}

// leaveItem returns the preview to the pager of the other hits.
func (s *Section) leaveItem() {
	if !s.itemOn {
		return
	}
	s.itemOn = false
	s.pvFocus(s.focused && s.area == resultsArea && s.preview)
}

// readItem reads what the item preview of h still lacks, once h is seeded
// with what the hit holds.
func (s *Section) readItem(h core.SearchHit) tea.Cmd {
	it := core.ItemFromHit(h)
	s.items.Seed(it)
	return s.items.Ensure(it.Target, itempreview.Needs(itempreview.Full, it.Target.Kind == core.KindPull))
}

// readHit reads the preview of h beyond what the hit holds.
func (s *Section) readHit(h core.SearchHit) tea.Cmd {
	if isItem(h) {
		return s.readItem(h)
	}
	if s.previewer == nil {
		return nil
	}
	return s.readExtra(h)
}

// pvCapturing reports whether the pager of the preview takes every key.
func (s *Section) pvCapturing() bool {
	if s.itemOn {
		return s.item.Capturing()
	}
	return s.pv.Capturing()
}

// pvPress gives a key to the pager of the preview.
func (s *Section) pvPress(msg tea.KeyPressMsg) tea.Cmd {
	if s.itemOn {
		return s.item.Press(msg)
	}
	var cmd tea.Cmd
	s.pv, cmd = s.pv.Update(msg)
	return cmd
}

// pvFocus gives the keys to the pager of the preview that is on view, or takes
// them from both.
func (s *Section) pvFocus(on bool) {
	s.item.Focus(on && s.itemOn)
	if on && !s.itemOn {
		s.pv.Focus()
		return
	}
	s.pv.Blur()
}

// pvScroll scrolls the pager of the preview by a row, though it has not the
// focus.
func (s *Section) pvScroll(down bool) tea.Cmd {
	if s.itemOn {
		return s.item.Scroll(down)
	}
	action := "up"
	if down {
		action = "down"
	}
	// The pager reads keys only while it has the focus.
	s.pv.Focus()
	var cmd tea.Cmd
	s.pv, cmd = s.pv.Update(keymap.ActionPress(previewContext + "." + action))
	s.pv.Blur()
	return cmd
}

// pvView draws the pager of the preview.
func (s *Section) pvView() string {
	if s.itemOn {
		return s.item.Draw(s.pvW, s.pvH)
	}
	return s.pv.View()
}

// pvSetSize sizes the pager of the preview.
func (s *Section) pvSetSize(w, h int) {
	s.pvW, s.pvH = w, h
	s.pv.SetSize(w, h)
	s.item.SetSize(w, h)
}

// activePager is the pager of the preview that is on view, for the help to
// list its keys.
func (s *Section) activePager() *pager.Model {
	if s.itemOn {
		return s.item.Pager()
	}
	return &s.pv
}

// restartItems drops the reads of the item preview that are out, as the query
// they were for is replaced.
func (s *Section) restartItems(ctx context.Context) { s.items.Restart(ctx) }

// previewLayer returns the keys of the preview.
func (s *Section) previewLayer() keyhelp.Layer {
	return ui.PagerLayer(previewContext, s.activePager(), s.keys.Select, s.keys.Refresh)
}
