package core

import "time"

// Fields is a set of the parts of an ItemPreview.
type Fields uint32

// The parts of an ItemPreview.
const (
	// FieldHead is the title, state, draft flag, author, dates and url.
	FieldHead Fields = 1 << iota
	FieldLabels
	FieldAssignees
	FieldBody
	// FieldBlockers is for issues only.
	FieldBlockers
	// FieldCommentTail is the last few comments and their total.
	FieldCommentTail
	// FieldPull is the branches, the changed lines and files, and the review
	// decision.
	FieldPull
	FieldReviews
	FieldChecks
	// FieldCommits is for pull requests only, and needs FieldPull for the
	// head commit.
	FieldCommits
	// FieldReferencedBy is for issues only: the pull requests that reference it.
	FieldReferencedBy
)

// ItemHead is the line of facts at the top of a preview.
type ItemHead struct {
	Title     string      `json:"title"`
	State     State       `json:"state"`
	Reason    StateReason `json:"reason,omitzero"`
	Draft     bool        `json:"draft,omitzero"`
	URL       string      `json:"url"`
	Author    string      `json:"author"`
	CreatedAt time.Time   `json:"created_at,omitzero"`
	UpdatedAt time.Time   `json:"updated_at,omitzero"`
}

// PullFacts are the parts of a pull request that an issue has none of.
type PullFacts struct {
	Head, Base, HeadSHA                string
	Additions, Deletions, ChangedFiles int
	ReviewDecision                     ReviewDecision
}

// BlockerList is the issues that block an issue. Supported is false on a
// server without issue dependencies.
type BlockerList struct {
	Items     []Reference
	Total     int
	Supported bool
}

// CommentTail is the last few comments, the oldest first, of Total.
type CommentTail struct {
	Items []PreviewComment
	Total int
}

// CommitList is the commits of a pull request. Capped reports that GitHub
// lists fewer than there are.
type CommitList struct {
	Items  []PullCommit
	Capped bool
}

// ItemPreview is everything a preview of an issue or pull request can show.
// Each part is a Field, so a part that was not read differs from one that
// was read and is empty.
type ItemPreview struct {
	// Target names the item; its Kind tells an issue from a pull request.
	Target       Target                 `json:"target"`
	Head         Field[ItemHead]        `json:"head,omitzero"`
	Labels       Field[[]Label]         `json:"labels,omitzero"`
	Assignees    Field[[]string]        `json:"assignees,omitzero"`
	Body         Field[string]          `json:"body,omitzero"`
	Blockers     Field[BlockerList]     `json:"blockers,omitzero"`
	Comments     Field[CommentTail]     `json:"comments,omitzero"`
	Pull         Field[PullFacts]       `json:"pull,omitzero"`
	Reviews      Field[[]PreviewReview] `json:"reviews,omitzero"`
	Checks       Field[CheckCounts]     `json:"checks,omitzero"`
	Commits      Field[CommitList]      `json:"commits,omitzero"`
	ReferencedBy Field[[]Reference]     `json:"referenced_by,omitzero"`
}

// ItemPreviewSchema is bumped when a field of ItemPreview changes shape or
// meaning, so stored copies are dropped.
const ItemPreviewSchema = 1

// Has returns the set of parts that are loaded.
func (p ItemPreview) Has() Fields {
	var f Fields
	for _, b := range []struct {
		bit    Fields
		loaded bool
	}{
		{FieldHead, p.Head.Loaded},
		{FieldLabels, p.Labels.Loaded},
		{FieldAssignees, p.Assignees.Loaded},
		{FieldBody, p.Body.Loaded},
		{FieldBlockers, p.Blockers.Loaded},
		{FieldCommentTail, p.Comments.Loaded},
		{FieldPull, p.Pull.Loaded},
		{FieldReviews, p.Reviews.Loaded},
		{FieldChecks, p.Checks.Loaded},
		{FieldCommits, p.Commits.Loaded},
		{FieldReferencedBy, p.ReferencedBy.Loaded},
	} {
		if b.loaded {
			f |= b.bit
		}
	}
	return f
}

// Merge takes each part of q that is loaded, and keeps the others.
func (p *ItemPreview) Merge(q ItemPreview) {
	p.Head.Take(q.Head)
	p.Labels.Take(q.Labels)
	p.Assignees.Take(q.Assignees)
	p.Body.Take(q.Body)
	p.Blockers.Take(q.Blockers)
	p.Comments.Take(q.Comments)
	p.Pull.Take(q.Pull)
	p.Reviews.Take(q.Reviews)
	p.Checks.Take(q.Checks)
	p.Commits.Take(q.Commits)
	p.ReferencedBy.Take(q.ReferencedBy)
}

// IsPull reports whether the item is a pull request.
func (p ItemPreview) IsPull() bool {
	return p.Target.Kind == KindPull
}

// ItemFromReference builds the placeholder a row gives before anything is
// read. The head is not marked loaded, so a Seed of it only creates the item,
// and an Ensure still reads the head.
func ItemFromReference(r Reference) ItemPreview {
	t := r.Target
	return ItemPreview{
		Target: t,
		Head: Field[ItemHead]{Value: ItemHead{
			Title: r.Title, State: r.State, Reason: r.Reason, Draft: r.Draft, URL: r.URL,
		}},
	}
}

func previewHead(r Reference, author string, created, updated time.Time) Field[ItemHead] {
	return Known(ItemHead{
		Title: r.Title, State: r.State, Reason: r.Reason, Draft: r.Draft, URL: r.URL,
		Author: author, CreatedAt: created, UpdatedAt: updated,
	})
}

// ItemFromIssue builds the preview an issue read gives: the head, labels,
// assignees, body, blockers and the comment tail.
func ItemFromIssue(p IssuePreview) ItemPreview {
	t := p.Target
	t.Kind = KindIssue
	return ItemPreview{
		Target:    t,
		Head:      previewHead(p.Reference, p.Author, p.CreatedAt, p.UpdatedAt),
		Labels:    Known(p.Labels),
		Assignees: Known(p.Assignees),
		Body:      Known(p.Body),
		Blockers: Known(BlockerList{
			Items: p.Blockers, Total: p.BlockersTotal, Supported: p.BlockersSupported,
		}),
		Comments: Known(CommentTail{Items: p.Comments, Total: p.CommentsTotal}),
	}
}

// ItemFromPull builds the preview a pull request read gives: the head, labels,
// assignees, body, the pull facts, reviews, checks and the comment tail.
func ItemFromPull(p PullPreview) ItemPreview {
	t := p.Target
	t.Kind = KindPull
	return ItemPreview{
		Target:    t,
		Head:      previewHead(p.Reference, p.Author, time.Time{}, p.UpdatedAt),
		Labels:    Known(p.Labels),
		Assignees: Known(p.Assignees),
		Body:      Known(p.Body),
		Pull: Known(PullFacts{
			Head: p.Head, Base: p.Base, HeadSHA: p.HeadSHA,
			Additions: p.Additions, Deletions: p.Deletions, ChangedFiles: p.ChangedFiles,
			ReviewDecision: p.ReviewDecision,
		}),
		Reviews:  Known(p.Reviews),
		Checks:   Known(p.Checks),
		Comments: Known(CommentTail{Items: p.Comments, Total: p.CommentsTotal}),
	}
}

// ItemFromHit builds the preview a search hit of issues or pull requests
// gives: the head, labels, assignees and body. The comments are only a count
// in the hit, so they are not loaded. A hit of another kind gives an empty
// preview.
func ItemFromHit(h SearchHit) ItemPreview {
	var kind NumberKind
	switch h.Kind {
	case SearchIssues:
		kind = KindIssue
	case SearchPulls:
		kind = KindPull
	default:
		return ItemPreview{}
	}
	i := h.Issue
	assignees := make([]string, 0, len(i.Assignees))
	for _, a := range i.Assignees {
		assignees = append(assignees, a.Login)
	}
	p := ItemPreview{
		Target: Target{Repo: i.Repo, Number: i.Number, Kind: kind},
		Head: Known(ItemHead{
			Title:     i.Title,
			State:     i.State,
			Reason:    i.Reason,
			Draft:     h.Draft,
			URL:       i.URL,
			Author:    i.Author.Login,
			CreatedAt: i.CreatedAt,
			UpdatedAt: i.UpdatedAt,
		}),
		Labels:    Known(i.Labels),
		Assignees: Known(assignees),
	}
	// A hit served from the cache can lack the body, and an empty one cannot
	// be told from a missing one, so it is read once rather than taken as final.
	if i.Body != "" {
		p.Body = Known(i.Body)
	} else {
		p.Assignees = Field[[]string]{}
	}
	return p
}
