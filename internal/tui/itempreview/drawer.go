package itempreview

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
)

// drawnKey names the text of a preview at a width.
type drawnKey struct {
	key   string
	width int
}

// Row is the hovered row to draw the preview of.
type Row struct {
	// Key names the row, and "" when nothing is hovered.
	Key  string
	Item dev.Item
	// Refs feeds the preview of a header: the items under it.
	Refs []core.Reference
	// Loaded says that the tree has its rows, so that an empty one shows
	// nothing rather than loading.
	Loaded bool
	// Stamp changes when the links or rows change, which drops the drawn text.
	Stamp int
}

// Drawer draws the compact preview of the row of a tree from a Store, once
// per width until what it shows changes. It is used by pointer.
type Drawer struct {
	*Store
	drawn map[drawnKey]string
	ver   int
	stamp int
}

// NewDrawer returns a Drawer over s.
func NewDrawer(s *Store) *Drawer {
	return &Drawer{Store: s, drawn: map[drawnKey]string{}}
}

// rowTarget names the item of a row, when it has a preview to read.
func rowTarget(it dev.Item) (core.Target, core.Fields, bool) {
	t := it.Ref.Target
	if it.Ref.Problem != "" {
		return t, 0, false
	}
	switch it.Kind {
	case dev.Issue, dev.Blocker:
		t.Kind = core.KindIssue
		return t, issueFields, true
	case dev.Pull:
		t.Kind = core.KindPull
		return t, pullFields, true
	case dev.Header, dev.More, dev.None:
	}
	return t, 0, false
}

// Show seeds the store with the row and returns the read of what its preview
// shows, if any.
func (d *Drawer) Show(it dev.Item) tea.Cmd {
	t, needs, ok := rowTarget(it)
	if !ok {
		return nil
	}
	ref := it.Ref
	ref.Target = t
	d.Seed(core.ItemFromReference(ref))
	return d.Ensure(t, needs)
}

// View is the preview of the row.
func (d *Drawer) View(r Row, o Options) string {
	if r.Stamp != d.stamp || d.Version() != d.ver {
		clear(d.drawn)
		d.stamp, d.ver = r.Stamp, d.Version()
	}
	if r.Key == "" {
		if r.Loaded {
			return Nothing(o)
		}
		return Loading(o)
	}
	k := drawnKey{r.Key, o.Width}
	if s, ok := d.drawn[k]; ok {
		return s
	}
	if r.Item.Kind == dev.Header {
		s := HeaderPreview(r.Refs, o)
		d.drawn[k] = s
		return s
	}
	t, needs, ok := rowTarget(r.Item)
	if !ok {
		// A row of More or None has nothing to read, so it has nothing to wait for.
		return Nothing(o)
	}
	p := d.Get(t)
	if p.Has()&needs != needs {
		if d.Failed(t, needs) {
			return Nothing(o)
		}
		return Loading(o)
	}
	var s string
	if p.IsPull() {
		s = PullPreview(pullOf(p), o)
	} else {
		s = IssuePreview(issueOf(p), o)
	}
	d.drawn[k] = s
	return s
}

func refOf(p core.ItemPreview) core.Reference {
	h := p.Head.Value
	return core.Reference{Target: p.Target, Title: h.Title, State: h.State, Reason: h.Reason, Draft: h.Draft, URL: h.URL}
}

// issueOf gives the parts of an issue's preview that the compact text shows.
func issueOf(p core.ItemPreview) core.IssuePreview {
	h := p.Head.Value
	return core.IssuePreview{
		Reference: refOf(p), Author: h.Author, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
		Labels: p.Labels.Value, Assignees: p.Assignees.Value, Body: p.Body.Value,
		Blockers: p.Blockers.Value.Items, BlockersTotal: p.Blockers.Value.Total,
		BlockersSupported: p.Blockers.Value.Supported,
		Comments:          p.Comments.Value.Items, CommentsTotal: p.Comments.Value.Total,
	}
}

// pullOf gives the parts of a pull request's preview that the compact text
// shows.
func pullOf(p core.ItemPreview) core.PullPreview {
	h, f := p.Head.Value, p.Pull.Value
	return core.PullPreview{
		Reference: refOf(p), Author: h.Author, UpdatedAt: h.UpdatedAt,
		Head: f.Head, Base: f.Base, HeadSHA: f.HeadSHA,
		Additions: f.Additions, Deletions: f.Deletions, ChangedFiles: f.ChangedFiles,
		ReviewDecision: f.ReviewDecision, Reviews: p.Reviews.Value,
		Labels: p.Labels.Value, Assignees: p.Assignees.Value, Checks: p.Checks.Value,
		Body: p.Body.Value, Comments: p.Comments.Value.Items, CommentsTotal: p.Comments.Value.Total,
	}
}
