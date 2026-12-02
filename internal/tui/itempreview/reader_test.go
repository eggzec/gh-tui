package itempreview

import (
	"context"
	"testing"
	"time"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/service/pulls"
	"github.com/eggzec/gh-tui/internal/service/refs"
)

type fakeRefsService struct {
	r     core.References
	m     core.Page[core.Reference]
	rq    refs.Query
	mq    refs.MentionsQuery
	calls int
}

func (f *fakeRefsService) References(_ context.Context, q refs.Query) (core.References, error) {
	f.rq = q
	f.calls++
	return f.r, nil
}

func (f *fakeRefsService) Mentions(_ context.Context, q refs.MentionsQuery) (core.Page[core.Reference], error) {
	f.mq = q
	return f.m, nil
}

func TestReferencesFrom(t *testing.T) {
	other := core.RepoRef{Owner: "acme", Name: "lib"}
	noRepo := core.Reference{Target: core.Target{Number: 5, Kind: core.KindPull}, Title: "Written"}
	f := &fakeRefsService{
		r: core.References{
			Closing: []core.Reference{pull(3, "Closing", core.StateOpen, false)},
			Written: []core.Reference{noRepo, issue(self, 8, "An issue", core.StateOpen)},
		},
		m: core.Page[core.Reference]{Items: []core.Reference{
			pull(3, "Closing again", core.StateOpen, false),
			{Target: core.Target{Repo: other, Number: 3, Kind: core.KindPull}, Title: "Elsewhere"},
			{Target: core.Target{Repo: self, Number: 5, Kind: core.KindPull}, Title: "Same as written"},
			{Target: core.Target{Repo: self, Number: 9}, Title: "Unknown kind"},
		}},
	}
	upd := time.Unix(100, 0)
	got, err := ReferencesFrom(f).ReferencingPulls(t.Context(), core.Target{Repo: self, Number: 1, Kind: core.KindIssue}, upd)
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 0, len(got))
	for _, r := range got {
		titles = append(titles, r.Title)
		if !r.Target.HasRepo() {
			t.Errorf("%q has no repository", r.Title)
		}
	}
	want := []string{"Closing", "Written", "Elsewhere"}
	if len(titles) != len(want) {
		t.Fatalf("titles = %v, want %v", titles, want)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("titles = %v, want %v", titles, want)
		}
	}
	if f.rq.Repo != self || f.rq.Number != 1 || !f.rq.Updated.Equal(upd) || f.rq.Pull {
		t.Errorf("references query = %+v", f.rq)
	}
	if f.mq.Repo != self || f.mq.Number != 1 || f.mq.Cursor != "" || f.mq.Pull {
		t.Errorf("mentions query = %+v", f.mq)
	}
}

type fakeCommitsService struct {
	q   pulls.PullCommitsQuery
	val core.PullCommits
}

func (f *fakeCommitsService) CachedPullCommits(q pulls.PullCommitsQuery) (core.PullCommits, bool) {
	f.q = q
	return f.val, true
}

func (f *fakeCommitsService) PullCommits(_ context.Context, q pulls.PullCommitsQuery) (core.PullCommits, error) {
	f.q = q
	return f.val, nil
}

func TestCommitsFrom(t *testing.T) {
	f := &fakeCommitsService{val: core.PullCommits{Commits: []core.PullCommit{{}}, Capped: true}}
	c := CommitsFrom(f)
	tg := core.Target{Repo: self, Number: 4, Kind: core.KindPull}
	v, ok := c.CachedCommits(tg, "abc")
	if !ok || !v.Capped || f.q != (pulls.PullCommitsQuery{Repo: self, Number: 4, Head: "abc"}) {
		t.Errorf("cached = %+v %v, query %+v", v, ok, f.q)
	}
	f.q = pulls.PullCommitsQuery{}
	v, err := c.Commits(t.Context(), tg, "def")
	if err != nil || len(v.Commits) != 1 || f.q.Head != "def" {
		t.Errorf("read = %+v %v, query %+v", v, err, f.q)
	}
}
