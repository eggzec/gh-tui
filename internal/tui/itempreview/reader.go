package itempreview

import (
	"context"
	"slices"
	"time"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/service/pulls"
	"github.com/eggzec/gh-tui/internal/service/refs"
)

// Reader is what [Store] reads. The host adapts its service to it.
type Reader interface {
	CachedIssue(t core.Target) (core.IssuePreview, bool)
	Issue(ctx context.Context, t core.Target) (core.IssuePreview, error)
	CachedPull(t core.Target) (core.PullPreview, bool)
	Pull(ctx context.Context, t core.Target) (core.PullPreview, error)
	// CachedComments and Comments read the page of the comments of an issue or
	// pull request after cursor, "" for the first.
	CachedComments(t core.Target, cursor string) (core.Page[core.Comment], bool)
	Comments(ctx context.Context, t core.Target, cursor string) (core.Page[core.Comment], error)
}

// PreviewService is what the previews of the rows read. *pulls.Service
// satisfies it.
type PreviewService interface {
	CachedIssuePreview(q pulls.PreviewQuery) (core.IssuePreview, bool)
	IssuePreview(ctx context.Context, q pulls.PreviewQuery) (core.IssuePreview, error)
	CachedPullPreview(q pulls.PreviewQuery) (core.PullPreview, bool)
	PullPreview(ctx context.Context, q pulls.PreviewQuery) (core.PullPreview, error)
	// CachedComments and Comments page the comments of an issue as well as
	// of a pull request, since both are comments of an issue to GitHub.
	CachedComments(q pulls.CommentsQuery) (core.Page[core.Comment], bool)
	Comments(ctx context.Context, q pulls.CommentsQuery) (core.Page[core.Comment], error)
}

var _ PreviewService = (*pulls.Service)(nil)

// ServiceReader adapts a PreviewService to the Reader of the previews.
func ServiceReader(s PreviewService) Reader { return serviceReader{s} }

type serviceReader struct{ s PreviewService }

func previewQuery(t core.Target) pulls.PreviewQuery {
	return pulls.PreviewQuery{Repo: t.Repo, Number: t.Number}
}

func commentsQuery(t core.Target, cursor string) pulls.CommentsQuery {
	return pulls.CommentsQuery{Repo: t.Repo, Number: t.Number, Cursor: cursor}
}

// CommitsService is what the commits of a pull request are read from.
// *pulls.Service satisfies it.
type CommitsService interface {
	CachedPullCommits(q pulls.PullCommitsQuery) (core.PullCommits, bool)
	PullCommits(ctx context.Context, q pulls.PullCommitsQuery) (core.PullCommits, error)
}

var _ CommitsService = (*pulls.Service)(nil)

// CommitsFrom adapts a CommitsService to a CommitsReader.
func CommitsFrom(s CommitsService) CommitsReader { return commitsFrom{s} }

type commitsFrom struct{ s CommitsService }

func commitsQuery(t core.Target, head string) pulls.PullCommitsQuery {
	return pulls.PullCommitsQuery{Repo: t.Repo, Number: t.Number, Head: head}
}

func (c commitsFrom) CachedCommits(t core.Target, head string) (core.PullCommits, bool) {
	return c.s.CachedPullCommits(commitsQuery(t, head))
}

func (c commitsFrom) Commits(ctx context.Context, t core.Target, head string) (core.PullCommits, error) {
	return c.s.PullCommits(ctx, commitsQuery(t, head))
}

// ReferencesService is what the references of an issue are read from.
// *refs.Service satisfies it.
type ReferencesService interface {
	References(ctx context.Context, q refs.Query) (core.References, error)
	Mentions(ctx context.Context, q refs.MentionsQuery) (core.Page[core.Reference], error)
}

var _ ReferencesService = (*refs.Service)(nil)

// ReferencesFrom adapts a ReferencesService to a ReferencesReader. It lists
// the pull requests that close the issue, then those that link it in their
// text, then the first page of those that mention it, each once.
func ReferencesFrom(s ReferencesService) ReferencesReader { return referencesFrom{s} }

type referencesFrom struct{ s ReferencesService }

func (r referencesFrom) ReferencingPulls(ctx context.Context, t core.Target, updated time.Time) ([]core.Reference, error) {
	refsOf, err := r.s.References(ctx, refs.Query{Repo: t.Repo, Number: t.Number, Updated: updated})
	if err != nil {
		return nil, err
	}
	m, err := r.s.Mentions(ctx, refs.MentionsQuery{Repo: t.Repo, Number: t.Number})
	if err != nil {
		return nil, err
	}
	all := slices.Concat(refsOf.Closing, refsOf.Written, m.Items)
	seen := make(map[string]bool, len(all))
	var out []core.Reference
	for i := range all {
		ref := all[i]
		if ref.Target.Kind != core.KindPull {
			continue
		}
		if !ref.Target.HasRepo() {
			ref.Target.Repo = t.Repo
		}
		if k := ref.Target.String(); !seen[k] {
			seen[k] = true
			out = append(out, ref)
		}
	}
	return out, nil
}

func (r serviceReader) CachedComments(t core.Target, cursor string) (core.Page[core.Comment], bool) {
	return r.s.CachedComments(commentsQuery(t, cursor))
}

func (r serviceReader) Comments(ctx context.Context, t core.Target, cursor string) (core.Page[core.Comment], error) {
	return r.s.Comments(ctx, commentsQuery(t, cursor))
}

func (r serviceReader) CachedIssue(t core.Target) (core.IssuePreview, bool) {
	return r.s.CachedIssuePreview(previewQuery(t))
}

func (r serviceReader) Issue(ctx context.Context, t core.Target) (core.IssuePreview, error) {
	return r.s.IssuePreview(ctx, previewQuery(t))
}

func (r serviceReader) CachedPull(t core.Target) (core.PullPreview, bool) {
	return r.s.CachedPullPreview(previewQuery(t))
}

func (r serviceReader) Pull(ctx context.Context, t core.Target) (core.PullPreview, error) {
	return r.s.PullPreview(ctx, previewQuery(t))
}
