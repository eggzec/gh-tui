package itempreview

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
)

// CommitsReader reads the commits of a pull request at a head commit. A Store
// without one hides the commits.
type CommitsReader interface {
	CachedCommits(t core.Target, headSHA string) (core.PullCommits, bool)
	Commits(ctx context.Context, t core.Target, headSHA string) (core.PullCommits, error)
}

// ReferencesReader reads the pull requests that refer to an issue. updated is
// when the issue last changed, or zero when that is not known. A Store without
// one hides the section.
type ReferencesReader interface {
	ReferencingPulls(ctx context.Context, t core.Target, updated time.Time) ([]core.Reference, error)
}

// group is one read that fills several parts of a preview at once.
type group int

const (
	gIssue group = iota
	gPull
	gCommits // after gPull, which knows the head commit
	gRefs
	numGroups
)

const (
	issueFields = core.FieldHead | core.FieldLabels | core.FieldAssignees | core.FieldBody |
		core.FieldBlockers | core.FieldCommentTail
	pullFields = core.FieldHead | core.FieldLabels | core.FieldAssignees | core.FieldBody |
		core.FieldPull | core.FieldReviews | core.FieldChecks | core.FieldCommentTail
)

// fills is what a group brings.
func (g group) fills() core.Fields {
	switch g {
	case gIssue:
		return issueFields
	case gPull:
		return pullFields
	case gCommits:
		return core.FieldCommits
	case gRefs:
		return core.FieldReferencedBy
	case numGroups:
	}
	return 0
}

// forKind reports whether a group reads items of that kind.
func (g group) forKind(k core.NumberKind) bool {
	switch g {
	case gIssue, gRefs:
		return k == core.KindIssue
	case gPull, gCommits:
		return k == core.KindPull
	case numGroups:
	}
	return false
}

// only keeps the parts of p that f names.
func only(p core.ItemPreview, f core.Fields) core.ItemPreview {
	q := core.ItemPreview{Target: p.Target}
	if f&core.FieldHead != 0 {
		q.Head = p.Head
	}
	if f&core.FieldLabels != 0 {
		q.Labels = p.Labels
	}
	if f&core.FieldAssignees != 0 {
		q.Assignees = p.Assignees
	}
	if f&core.FieldBody != 0 {
		q.Body = p.Body
	}
	if f&core.FieldBlockers != 0 {
		q.Blockers = p.Blockers
	}
	if f&core.FieldCommentTail != 0 {
		q.Comments = p.Comments
	}
	if f&core.FieldPull != 0 {
		q.Pull = p.Pull
	}
	if f&core.FieldReviews != 0 {
		q.Reviews = p.Reviews
	}
	if f&core.FieldChecks != 0 {
		q.Checks = p.Checks
	}
	if f&core.FieldCommits != 0 {
		q.Commits = p.Commits
	}
	if f&core.FieldReferencedBy != 0 {
		q.ReferencedBy = p.ReferencedBy
	}
	return q
}

// fetchedMsg is what a read of one group of one item brought.
type fetchedMsg struct {
	id    int64
	t     core.Target
	g     group
	gen   int
	patch core.ItemPreview
	err   error
}

// read returns the command that reads group g of the item e holds.
func (s *Store) read(g group, e *entry) tea.Cmd {
	t, id, gen, ctx := e.p.Target, s.id, s.gen, s.ctx
	r, commits, refs := s.r, s.commits, s.refs
	sha := e.p.Pull.Value.HeadSHA
	updated := e.p.Head.Value.UpdatedAt
	return func() tea.Msg {
		m := fetchedMsg{id: id, t: t, g: g, gen: gen}
		switch g {
		case gIssue:
			v, err := r.Issue(ctx, t)
			m.err = err
			if err == nil {
				m.patch = core.ItemFromIssue(v)
			}
		case gPull:
			v, err := r.Pull(ctx, t)
			m.err = err
			if err == nil {
				m.patch = core.ItemFromPull(v)
			}
		case gCommits:
			v, err := commits.Commits(ctx, t, sha)
			m.err = err
			if err == nil {
				m.patch = core.ItemPreview{Target: t, Commits: core.Known(core.CommitList{Items: v.Commits, Capped: v.Capped})}
			}
		case gRefs:
			v, err := refs.ReferencingPulls(ctx, t, updated)
			m.err = err
			if err == nil {
				m.patch = core.ItemPreview{Target: t, ReferencedBy: core.Known(v)}
			}
		case numGroups:
		}
		return m
	}
}

// ready reports whether group g can start: its reader is set and what it
// depends on is loaded.
func (s *Store) ready(g group, e *entry) bool {
	switch g {
	case gIssue, gPull:
		return s.r != nil
	case gCommits:
		return s.commits != nil && e.p.Pull.Loaded
	case gRefs:
		return s.refs != nil
	case numGroups:
	}
	return false
}
