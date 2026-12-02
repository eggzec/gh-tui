package itempreview

import (
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
)

// TargetOf names the item of a row of a tree, when it has a preview to read.
func TargetOf(it dev.Item) (core.Target, bool) {
	t, _, ok := rowTarget(it)
	return t, ok
}

// rowTarget names the item of a row, when it has a preview to read, and what
// the preview needs of it.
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

func refOf(p core.ItemPreview) core.Reference {
	h := p.Head.Value
	return core.Reference{Target: p.Target, Title: h.Title, State: h.State, Reason: h.Reason, Draft: h.Draft, URL: h.URL}
}

// issueOf gives the parts of an issue's preview that its header shows.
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

// pullOf gives the parts of a pull request's preview that its header shows.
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
