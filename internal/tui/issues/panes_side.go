package issues

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	issuesvc "github.com/eggzec/gh-tui/internal/service/issues"
	refssvc "github.com/eggzec/gh-tui/internal/service/refs"
	"github.com/eggzec/gh-tui/internal/tui/itempreview"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/involved"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
	"github.com/eggzec/gh-tui/pkg/bubbles/panes"
	"github.com/eggzec/gh-tui/pkg/bubbles/treeview"
)

// ctxSideInvolved is the context whose tree keys the side panes use: the
// trees are those of the pull request modal, so the keys are the same.
const ctxSideInvolved = "pull_involved"

// ctxPreview is the context of the keys of the preview beside a list, which
// the pull request modal shares.
const ctxPreview = "pull_preview"

// sideKeys returns the tree keys of the side panes: the context has no mark
// action, which a tree of people or issues has nothing to mark for.
func sideKeys(keys config.Keymap) treeview.KeyMap {
	return treeview.NewKeyMap(ui.WithoutMark(ui.Lookup(keys, ctxSideInvolved)))
}

// sidePanes are the Involved and Development panes: the people of the issue,
// and the pull requests that close it.
type sidePanes struct {
	inv   involved.Model
	invSt involved.Styles
	// invData is what the Involved pane lists, which its previews read.
	invData involved.Data
	dev     dev.Model
	devSt   dev.Styles
	deps    treeview.Model
	desc    descPane
	// refs and mentions are what the Development pane lists.
	refs     core.References
	mentions core.Page[core.Reference]
	// pager shows the preview of the hovered row of the Involved, Development
	// and Blockers panes, or is nil without a service. devHov and depHov are the
	// rows it follows, which the last row with something to preview stays.
	store          *itempreview.Store
	pager          *itempreview.Pager
	devHov, depHov dev.Item
	// text is what the pager shows in place of an item, under textName.
	textName, text string
}

// linksMsg is what a read of the references of the issue brought.
type linksMsg struct {
	id   int64
	refs core.References
	err  error
}

// mentionsMsg is what a read of the mentions of the issue brought.
type mentionsMsg struct {
	id   int64
	page core.Page[core.Reference]
	err  error
}

// newSide makes the panes with the keys of the trees.
func newSide(keys config.Keymap) *sidePanes {
	p := &sidePanes{inv: involved.New(), dev: dev.New(dev.Options{HideCloses: true})}
	p.desc.tree = newDesc(keys)
	p.inv.SetKeyMap(sideKeys(keys))
	p.dev.SetKeyMap(dev.NewKeyMap(keys))
	return p
}

// timelineItems returns the cached timeline of the issue, page by page.
func (m *detailModal) timelineItems() []core.TimelineItem {
	var out []core.TimelineItem
	cursor := ""
	for {
		p, ok := m.svc.CachedTimeline(issuesvc.TimelineQuery{Repo: m.repo, Number: m.number, Cursor: cursor})
		if !ok {
			return out
		}
		out = append(out, p.Items...)
		if p.Next == "" {
			return out
		}
		cursor = p.Next
	}
}

// refreshInvolved lists the people of the issue and of the timeline pages
// read so far.
func (m *detailModal) refreshInvolved() {
	p := m.side
	if p == nil {
		return
	}
	m.pages = m.pagesRead.Load()
	d := involved.Data{Author: m.issue.Author, Assignees: m.issue.Assignees, Items: m.timelineItems()}
	p.invData = d
	m.peek.set = false
	p.inv.SetData(d, involved.Options{Styles: p.invSt, HideReviewers: true})
}

// refreshSide shows the people and the links the modal has now.
func (m *detailModal) refreshSide() {
	p := m.side
	if p == nil {
		return
	}
	p.desc.look++
	p.invSt = involved.NewStyles(m.theme, m.icons)
	p.inv.SetStyles(m.theme.Tree(m.icons))
	p.deps.SetStyles(m.theme.Tree(m.icons))
	m.refreshInvolved()
	p.devSt = dev.NewStyles(m.theme, m.icons)
	p.dev.SetStyles(p.devSt)
	if p.pager != nil {
		p.pager.SetStyles(m.theme, m.icons)
		p.pager.Retry()
	}
	if m.refSvc != nil {
		if pg, ok := m.refSvc.CachedMentions(m.mentionsQuery(false)); ok {
			p.mentions = pg
		}
		if r, ok := m.refSvc.CachedReferences(m.refQuery(false)); ok {
			p.setLinks(r)
		}
	}
}

func (p *sidePanes) setLinks(r core.References) {
	p.refs = r
	p.showLinks()
}

// showLinks lists the pull requests that close the issue (Closed by), the items
// its own text names (Mentions) and those that name it (Referenced by), of the
// first page read.
func (p *sidePanes) showLinks() {
	p.dev.SetLinks(core.PullLinks{
		Linked:          p.refs.Closing,
		Mentions:        p.written(),
		MentionsCapped:  p.refs.Unresolved > 0 || p.refs.Failed > 0 || p.refs.CommentsRead < p.refs.CommentsTotal,
		Mentioned:       p.mentions.Items,
		MentionedTotal:  p.refs.Mentioned,
		MentionedCapped: p.mentions.Next != "",
	})
}

// written are the items that the body and the comments of the issue name,
// those that could be read.
func (p *sidePanes) written() []core.Reference {
	var out []core.Reference
	for i := range p.refs.Written {
		if p.refs.Written[i].Problem == "" {
			out = append(out, p.refs.Written[i])
		}
	}
	return out
}

func (m *detailModal) mentionsQuery(again bool) refssvc.MentionsQuery {
	return refssvc.MentionsQuery{Repo: m.repo, Number: m.number, Again: again}
}

// readMentions reads the first page of the items that mention the issue.
func (m *detailModal) readMentions(again bool) tea.Cmd {
	if m.refSvc == nil {
		return nil
	}
	svc, ctx, id, q := m.refSvc, m.ctx, m.id, m.mentionsQuery(again)
	return func() tea.Msg {
		pg, err := svc.Mentions(ctx, q)
		return mentionsMsg{id: id, page: pg, err: err}
	}
}

// receiveMentions takes the page of mentions that a read brought. A failed
// read leaves the group out; the closing links are shown without it.
func (m *detailModal) receiveMentions(msg mentionsMsg) tea.Cmd {
	if m.side == nil || msg.id != m.id || msg.err != nil {
		return nil
	}
	m.side.mentions = msg.page
	m.side.showLinks()
	if msg.page.Stale {
		return m.readMentions(true)
	}
	return nil
}

func (m *detailModal) refQuery(again bool) refssvc.Query {
	return refssvc.Query{Repo: m.repo, Number: m.number, Updated: m.issue.UpdatedAt, Again: again}
}

// readLinks reads the pull requests that close the issue. A read after a
// value that came back stale sets again, or it is served the kept value.
func (m *detailModal) readLinks(again bool) tea.Cmd {
	if m.refSvc == nil {
		return nil
	}
	svc, ctx, id, q := m.refSvc, m.ctx, m.id, m.refQuery(again)
	return func() tea.Msg {
		r, err := svc.References(ctx, q)
		return linksMsg{id: id, refs: r, err: err}
	}
}

// receiveLinks takes the references that a read brought.
func (m *detailModal) receiveLinks(msg linksMsg) tea.Cmd {
	if m.side == nil || msg.id != m.id {
		return nil
	}
	if msg.err != nil {
		if m.ctx.Err() == nil {
			m.side.dev.SetError(msg.err)
		}
		return nil
	}
	m.side.setLinks(msg.refs)
	if msg.refs.Stale {
		// The read again brings the value that reads the mentions.
		return m.readLinks(true)
	}
	return m.readMentions(false)
}

// sideBody is the body of the Involved or Development pane in box b.
func (m *detailModal) sideBody(b panes.Box) (string, bool) {
	p := m.side
	if p == nil {
		return "", false
	}
	if b.Pane == paneBlockers {
		return m.depsBody(b), true
	}
	if b.Pane != paneInvolved && b.Pane != paneDevelopment {
		return "", false
	}
	in := b.Rect.Inner()
	focus := m.ctl.Nav.Focus() == b.Pane
	if b.Pane == paneInvolved {
		p.inv.SetSize(in.W, in.H)
		if focus {
			p.inv.Focus()
		} else {
			p.inv.Blur()
		}
		return p.inv.View(), true
	}
	p.dev.SetSize(in.W, in.H)
	if focus {
		p.dev.Focus()
	} else {
		p.dev.Blur()
	}
	return p.dev.View(), true
}

// pressSide gives a key to the tree of the focused side pane, and reports
// whether there was one.
func (m *detailModal) pressSide(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	p := m.side
	if p == nil {
		return nil, false
	}
	var cmd tea.Cmd
	switch m.ctl.Nav.Focus() {
	case paneDescription:
		p.desc.tree, cmd = p.desc.tree.Update(msg)
	case paneInvolved:
		if keymap.Matches(msg, m.keys.Assign) {
			if p.inv.OnAssignees() {
				return m.openAssignees(), true
			}
			return nil, true
		}
		p.inv, cmd = p.inv.Update(msg)
	case paneDevelopment:
		if !p.dev.Loaded() {
			return nil, false
		}
		p.dev, cmd = p.dev.Update(msg)
	case paneBlockers:
		p.deps, cmd = p.deps.Update(msg)
	default:
		return nil, false
	}
	return cmd, true
}

// enterSide opens the issue or pull request of the row that enter reached in
// the Development tree, over the modal.
func (m *detailModal) enterSide(msg treeview.OpenMsg) tea.Cmd {
	p := m.side
	if p == nil {
		return nil
	}
	if msg.Tree == p.desc.tree.ID() {
		return nil
	}
	if msg.Tree == p.inv.ID() {
		var cmd tea.Cmd
		p.inv, cmd = p.inv.Update(msg)
		return cmd
	}
	if msg.Tree == p.deps.ID() {
		return m.enterDeps(msg)
	}
	if msg.Tree != p.dev.ID() {
		return nil
	}
	it, ok := p.dev.Item(msg.ID)
	if !ok {
		return nil
	}
	switch it.Kind {
	case dev.Issue, dev.Blocker, dev.Pull:
	default:
		return nil
	}
	r := it.Ref
	if r.Problem != "" {
		return ui.Notify(0, fmt.Sprintf("Can't read %s: %s.", r.Target, r.Problem))
	}
	// An item of unknown kind opens as a pull request, as its row shows it.
	if r.Target.Kind == core.KindIssue {
		return func() tea.Msg { return ui.OpenIssueMsg{Repo: r.Target.Repo, Number: r.Target.Number, Over: m} }
	}
	return func() tea.Msg { return ui.OpenPullMsg{Repo: r.Target.Repo, Number: r.Target.Number, Over: m} }
}
