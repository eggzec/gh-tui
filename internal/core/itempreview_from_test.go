package core

import "testing"

func TestItemFromReference(t *testing.T) {
	t.Parallel()
	r := Reference{Target: Target{Number: 3, Kind: KindIssue}, Title: "T", State: StateOpen}
	p := ItemFromReference(r)
	if p.Head.Loaded || p.Head.Value.Title != "T" || p.Head.Value.State != StateOpen {
		t.Fatalf("head = %+v", p.Head)
	}
	if p.Has() != 0 {
		t.Fatalf("Has = %b, want none", p.Has())
	}
}

func TestItemFromIssue(t *testing.T) {
	t.Parallel()
	p := ItemFromIssue(IssuePreview{
		Target:        Target{Number: 3},
		Title:         "T",
		Assignees:     []string{"a"},
		BlockersTotal: 2, BlockersSupported: true,
		Comments: []PreviewComment{{Author: "x"}}, CommentsTotal: 5,
	})
	want := FieldHead | FieldLabels | FieldAssignees | FieldBody | FieldBlockers | FieldCommentTail
	if p.Has() != want {
		t.Fatalf("Has = %b, want %b", p.Has(), want)
	}
	if p.Target.Kind != KindIssue || p.Comments.Value.Total != 5 || !p.Blockers.Value.Supported {
		t.Fatalf("preview = %+v", p)
	}
}

func TestItemFromPull(t *testing.T) {
	t.Parallel()
	p := ItemFromPull(PullPreview{HeadSHA: "abc", Head: "h", Base: "b", Assignees: []string{"a"}})
	want := FieldHead | FieldLabels | FieldAssignees | FieldBody | FieldPull | FieldReviews | FieldChecks | FieldCommentTail
	if p.Has() != want {
		t.Fatalf("Has = %b, want %b", p.Has(), want)
	}
	if !p.IsPull() || p.Pull.Value.HeadSHA != "abc" {
		t.Fatalf("preview = %+v", p)
	}
}
