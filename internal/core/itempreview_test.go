package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestItemPreviewHasMerge(t *testing.T) {
	head := Known(ItemHead{Title: "a"})
	tests := []struct {
		name     string
		base, in ItemPreview
		want     Fields
	}{
		{"empty", ItemPreview{}, ItemPreview{}, 0},
		{"head", ItemPreview{}, ItemPreview{Head: head}, FieldHead},
		{"empty slice is loaded", ItemPreview{}, ItemPreview{Labels: Known([]Label(nil))}, FieldLabels},
		{
			"adds to base",
			ItemPreview{Head: head},
			ItemPreview{Body: Known("x"), Checks: Known(CheckCounts{})},
			FieldHead | FieldBody | FieldChecks,
		},
		{
			"unloaded does not erase",
			ItemPreview{Head: head, Body: Known("x")},
			ItemPreview{Head: Field[ItemHead]{Value: ItemHead{Title: "junk"}}},
			FieldHead | FieldBody,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.base
			p.Merge(tt.in)
			if got := p.Has(); got != tt.want {
				t.Errorf("Has = %b, want %b", got, tt.want)
			}
		})
	}

	p := ItemPreview{Head: head}
	p.Merge(ItemPreview{Head: Known(ItemHead{Title: "b"})})
	if p.Head.Value.Title != "b" {
		t.Errorf("loaded part did not win: %q", p.Head.Value.Title)
	}
}

func TestItemPreviewHasEachField(t *testing.T) {
	all := ItemPreview{
		Head: Known(ItemHead{}), Labels: Known([]Label(nil)), Assignees: Known([]string(nil)),
		Body: Known(""), Blockers: Known(BlockerList{}), Comments: Known(CommentTail{}),
		Pull: Known(PullFacts{}), Reviews: Known([]PreviewReview(nil)), Checks: Known(CheckCounts{}),
		Commits: Known(CommitList{}), ReferencedBy: Known([]Reference(nil)),
	}
	if got, want := all.Has(), FieldReferencedBy<<1-1; got != want {
		t.Errorf("Has = %b, want %b", got, want)
	}
}

func TestItemPreviewJSON(t *testing.T) {
	p := ItemPreview{
		Target: Target{Repo: RepoRef{Owner: "acme", Name: "app"}, Number: 7, Kind: KindIssue},
		Head:   Known(ItemHead{Title: "T", State: StateOpen, URL: "u", Author: "a"}),
		Labels: Known([]Label(nil)),
	}
	got, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	// ItemPreviewSchema names the fixture: change the shape, bump it, add a new file.
	raw, err := os.ReadFile(fmt.Sprintf("testdata/itempreview_schema%d.json", ItemPreviewSchema))
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := json.Compact(&want, raw); err != nil {
		t.Fatal(err)
	}
	if string(got) != want.String() {
		t.Errorf("json = %s\nwant   %s", got, want.String())
	}

	var back ItemPreview
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, p) {
		t.Errorf("round trip = %+v, want %+v", back, p)
	}
	if back.Has() != FieldHead|FieldLabels {
		t.Errorf("Has after round trip = %b", back.Has())
	}
}

func TestItemFromHit(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	issue := Issue{
		Repo: RepoRef{Owner: "acme", Name: "app"}, Number: 7, Title: "T", Body: "B",
		State: StateClosed, Reason: ReasonNotPlanned, Author: User{Login: "ann"},
		Labels: []Label{{Name: "bug"}}, Assignees: []User{{Login: "bob"}},
		CreatedAt: at, UpdatedAt: at.Add(time.Hour), URL: "https://x/7", Comments: 3,
	}

	t.Run("issue", func(t *testing.T) {
		p := ItemFromHit(SearchHit{Kind: SearchIssues, Issue: issue})
		if p.IsPull() || p.Target.Kind != KindIssue || p.Target.Number != 7 || p.Target.Repo != issue.Repo {
			t.Errorf("target = %+v", p.Target)
		}
		if want := FieldHead | FieldLabels | FieldAssignees | FieldBody; p.Has() != want {
			t.Errorf("Has = %b, want %b", p.Has(), want)
		}
		h := p.Head.Value
		if h.Title != "T" || h.State != StateClosed || h.Reason != ReasonNotPlanned || h.Draft ||
			h.Author != "ann" || h.URL != "https://x/7" || !h.CreatedAt.Equal(at) || !h.UpdatedAt.Equal(at.Add(time.Hour)) {
			t.Errorf("head = %+v", h)
		}
		if !reflect.DeepEqual(p.Assignees.Value, []string{"bob"}) || p.Body.Value != "B" || len(p.Labels.Value) != 1 {
			t.Errorf("parts = %+v", p)
		}
	})

	t.Run("draft pull", func(t *testing.T) {
		issue := issue
		issue.State = StateOpen
		issue.Reason = ""
		issue.Assignees = nil
		p := ItemFromHit(SearchHit{Kind: SearchPulls, Issue: issue, Draft: true})
		if !p.IsPull() {
			t.Errorf("kind = %q", p.Target.Kind)
		}
		if !p.Head.Value.Draft {
			t.Error("draft not carried")
		}
		if !p.Assignees.Loaded || len(p.Assignees.Value) != 0 {
			t.Errorf("assignees = %+v, want loaded and empty", p.Assignees)
		}
		if p.Has()&(FieldPull|FieldCommentTail|FieldReviews|FieldChecks|FieldCommits) != 0 {
			t.Errorf("Has = %b, loaded more than the hit gives", p.Has())
		}
	})

	t.Run("no body", func(t *testing.T) {
		issue := issue
		issue.Body = ""
		p := ItemFromHit(SearchHit{Kind: SearchIssues, Issue: issue})
		if p.Body.Loaded || p.Assignees.Loaded {
			t.Errorf("body and assignees loaded from a hit with no body: %+v", p)
		}
	})

	t.Run("other kind", func(t *testing.T) {
		if p := ItemFromHit(SearchHit{Kind: SearchRepos}); p.Has() != 0 || p.Target.Number != 0 {
			t.Errorf("preview = %+v", p)
		}
	})
}
