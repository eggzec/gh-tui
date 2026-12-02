package issues

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/itempreview"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/conv"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/involved"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/slots"
	"github.com/eggzec/gh-tui/pkg/bubbles/panes"
)

// drawnPeek is the preview of an Involved row drawn, kept until its width, the
// people, the styles or the conversation change.
type drawnPeek struct {
	id    string
	ver   uint64
	width int
	body  string
	set   bool
}

// PreviewService is what the previews of the Development and Blockers rows
// read. *pulls.Service satisfies it.
type PreviewService = itempreview.PreviewService

// WithPreviews reads the previews of the Development and Blockers rows from
// svc. Without it those panes have none.
func WithPreviews(svc PreviewService, opts ...itempreview.Option) Option {
	return func(s *Section) { s.previews, s.previewOpts = svc, opts }
}

// paneSlots has one entry per pane, in the order of the panes. Description and
// Conversation have no preview beside them.
var paneSlots = [paneCount]slots.Slot[*detailModal]{
	paneInvolved - 1:    {Hovered: (*detailModal).hoveredInvolved, Preview: (*detailModal).involvedPreview, Info: (*detailModal).involvedInfo},
	paneDevelopment - 1: {Hovered: (*detailModal).hoveredDev, Preview: (*detailModal).devPreview},
	paneBlockers - 1:    {Hovered: (*detailModal).hoveredDeps, Preview: (*detailModal).depsPreview},
}

// involvedOptions are the options of the previews of the Involved rows, drawn
// width cells wide.
func (m *detailModal) involvedOptions(width int) involved.Options {
	return involved.Options{Styles: m.side.invSt, Width: width, HideReviewers: true, Noun: "issue"}
}

// hoveredInvolved names the row of the Involved pane for the preview, and the
// title of the preview's frame.
func (m *detailModal) hoveredInvolved() (id, title string, ok bool) {
	p := m.side
	if p == nil {
		return "", "", false
	}
	id, ok = p.inv.SelectedID()
	if !ok {
		return "", "", false
	}
	pv, ok := involved.PreviewOf(p.invData, id, m.involvedOptions(0))
	return id, pv.Title, ok
}

// involvedInfo is the info of the frame of the preview of the hovered row: the
// roles of a person.
func (m *detailModal) involvedInfo(b panes.Box) []string {
	if m.side == nil {
		return nil
	}
	pv, ok := involved.PreviewOf(m.side.invData, m.slots.Hover(b.Pane).ID, m.involvedOptions(b.Rect.Inner().W))
	if !ok || pv.Info == "" {
		return nil
	}
	return []string{pv.Info}
}

// involvedPreview is the preview of the hovered Involved row: a group's
// members, or a person's roles over what they wrote in the conversation.
func (m *detailModal) involvedPreview(b panes.Box) string {
	if m.side == nil || m.side.pager == nil {
		return m.theme.Muted.Render("no preview")
	}
	id := m.slots.Hover(b.Pane).ID
	return m.showText(b, "inv:"+id, m.involvedBody(id, b.Rect.Inner().W))
}

// showText draws text, under name, in the pager in place of an item.
func (m *detailModal) showText(b panes.Box, name, text string) string {
	p := m.side
	if p.textName != name || p.text != text {
		p.textName, p.text = name, text
		p.pager.ShowText(name, text)
	}
	in := b.Rect.Inner()
	return p.pager.Draw(in.W, in.H)
}

func (m *detailModal) involvedBody(id string, width int) string {
	d := &m.peek
	if d.set && d.ver == m.peekVer && d.width == width && d.id == id {
		return d.body
	}
	pv, ok := involved.PreviewOf(m.side.invData, id, m.involvedOptions(width))
	if !ok {
		return m.theme.Muted.Render("no preview")
	}
	peek := func(key string, n conv.Narrow, w int) (string, bool) {
		return m.conv.Peek(key, n, w)
	}
	body, final := involved.Draw(pv, m.convOn && m.conv.Ready(), peek, func(s string) string { return m.theme.Muted.Render(s) }, width)
	if final {
		// Until the conversation is read the text isn't final: draw it again
		// next time.
		*d = drawnPeek{id: id, ver: m.peekVer, width: width, body: body, set: true}
	}
	return body
}

// hoveredDev names the row of the Development tree for the preview.
func (m *detailModal) hoveredDev() (id, title string, ok bool) {
	p := m.side
	if p == nil || !p.dev.Loaded() {
		return "", "", false
	}
	id, title, it, ok := p.dev.Hovered()
	if ok {
		p.devHov = it
	}
	return id, title, ok
}

// hoveredDeps names the issue under the cursor of the Blockers tree for the
// preview. The roots have nothing to preview.
func (m *detailModal) hoveredDeps() (id, title string, ok bool) {
	p := m.side
	if p == nil {
		return "", "", false
	}
	n, found := p.deps.Selected()
	v, isDep := n.Value.(depNode)
	if !found || !isDep || v.dep.Number == 0 {
		return "", "", false
	}
	d := v.dep
	t := core.Target{Repo: refOf(m.repo, d).repo, Number: d.Number, Kind: core.KindIssue}
	kind, word := dev.Issue, "Issue "
	if d.IsPullRequest {
		t.Kind, kind, word = core.KindPull, dev.Pull, "Pull request "
	}
	p.depHov = dev.Item{Kind: kind, Ref: core.Reference{Target: t, Title: d.Title, URL: d.URL}}
	return "dep:" + core.RefKey(t), word + refOf(m.repo, d).label(m.repo), true
}

// devPreview is the body of the preview of the hovered Development row.
func (m *detailModal) devPreview(b panes.Box) string {
	return m.hoverPreview(b, m.side.devHov, true)
}

// depsPreview is the body of the preview of the hovered Blockers row.
func (m *detailModal) depsPreview(b panes.Box) string {
	return m.hoverPreview(b, m.side.depHov, false)
}

func (m *detailModal) hoverPreview(b panes.Box, it dev.Item, tree bool) string {
	p := m.side
	if p == nil || p.pager == nil {
		return m.theme.Muted.Render("no preview")
	}
	id := m.slots.Hover(b.Pane).ID
	o := m.previewOptions(b)
	switch {
	case id == "":
		if tree && !p.dev.Loaded() {
			return m.showText(b, "loading", itempreview.Loading(o))
		}
		return m.showText(b, "nothing", itempreview.Nothing(o))
	case it.Kind == dev.Header:
		return m.showText(b, id, itempreview.HeaderPreview(p.dev.Group(it.Group), o))
	}
	t, ok := itempreview.TargetOf(it)
	if !ok {
		return m.showText(b, "nothing", itempreview.Nothing(o))
	}
	if !p.pager.Shows(t) {
		// The row is under the cursor, but the pager has not been given it yet.
		return m.showText(b, "loading", itempreview.Loading(o))
	}
	in := b.Rect.Inner()
	return p.pager.Draw(in.W, in.H)
}

func (m *detailModal) previewOptions(b panes.Box) itempreview.Options {
	return itempreview.Options{Repo: m.repo, Styles: m.side.devSt, Now: m.now(), Width: b.Rect.Inner().W}
}

// updatePreview takes what the reads of the previews bring.
func (m *detailModal) updatePreview(msg tea.Msg) (tea.Cmd, bool) {
	p := m.side
	if p == nil || p.pager == nil {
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

// previewPager is the pager of the preview of the focused pane, when it has
// one beside its list.
func (m *detailModal) previewPager(l panes.Layout) (*itempreview.Pager, bool) {
	if m.side == nil || m.side.pager == nil || m.slots == nil {
		return nil, false
	}
	p := m.ctl.Nav.Focus()
	if _, ok := l.Box(p, panes.Preview); !ok || m.slots.Slot(p).Preview == nil {
		return nil, false
	}
	return m.side.pager, true
}

// pressPreview gives msg to the pager of the focused preview, which takes its
// own keys before the host's.
func (m *detailModal) pressPreview(l panes.Layout, msg tea.KeyPressMsg) (tea.Cmd, bool) {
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

// follow moves the previews to the rows the lists have under their cursors, and
// returns the read of the preview of the focused pane's row, when that pane
// shows a preview.
func (m *detailModal) follow() tea.Cmd {
	if m.slots == nil {
		return nil
	}
	l := m.paneLayout()
	m.sizeTrees(l)
	m.slots.Follow(m)
	p := m.side
	if p == nil || p.pager == nil {
		return nil
	}
	f := m.ctl.Nav.Focus()
	var it dev.Item
	switch f {
	case paneDevelopment:
		it = p.devHov
	case paneBlockers:
		it = p.depHov
	default:
		return nil
	}
	if _, ok := l.Box(f, panes.Preview); !ok {
		return nil
	}
	t, ok := itempreview.TargetOf(it)
	if !ok {
		return nil
	}
	ref := it.Ref
	ref.Target = t
	p.store.Seed(core.ItemFromReference(ref))
	in, _ := l.Box(f, panes.Preview)
	return p.pager.Show(t, m.previewOptions(in))
}

// sizeTrees gives the Development and Blockers trees the size they are drawn
// at, since a tree knows its hovered row only once it is sized, and the
// preview follows that row before the first draw.
func (m *detailModal) sizeTrees(l panes.Layout) {
	p := m.side
	if p == nil {
		return
	}
	if b, ok := l.Box(paneDevelopment, panes.List); ok {
		in := b.Rect.Inner()
		p.dev.SetSize(in.W, in.H)
		focusTree(&p.dev, m.ctl.Nav.Focus() == paneDevelopment)
	}
	if b, ok := l.Box(paneBlockers, panes.List); ok {
		in := b.Rect.Inner()
		p.deps.SetSize(in.W, in.H)
		focusTree(&p.deps, m.ctl.Nav.Focus() == paneBlockers)
	}
}

// focusTree focuses t, or blurs it.
func focusTree(t interface {
	Focus()
	Blur()
}, on bool) {
	if on {
		t.Focus()
	} else {
		t.Blur()
	}
}

// resetPreviews scrolls the previews back to their tops.
func (m *detailModal) resetPreviews() {
	for p := range paneCount {
		if paneSlots[p].Hovered == nil {
			continue
		}
		pane := panes.Pane(p + 1)
		m.slots.Previews().Reset(slots.Key{Pane: pane, ID: m.slots.Hover(pane).ID})
	}
}
