package itempreview

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
)

func TestHeaderPreviewPerGroup(t *testing.T) {
	bad := issue(self, 9, "unreadable", core.StateOpen)
	bad.Problem = "gone"
	links := core.PullLinks{
		Closes: []core.LinkedIssue{{Issue: issue(self, 1, "closed one", core.StateOpen)}},
		Linked: []core.Reference{pull(2, "linked one", core.StateOpen, false)},
		// The mentions also name what the item closes and what closes it, and one
		// that could not be read: none of them is a row under Mentions.
		Mentions: []core.Reference{
			issue(self, 3, "mention one", core.StateOpen),
			issue(self, 1, "closed one", core.StateOpen),
			pull(2, "linked one", core.StateOpen, false),
			bad,
		},
		Mentioned: []core.Reference{issue(self, 4, "referenced one", core.StateOpen), bad},
	}
	rows := dev.Build(links, dev.Options{Repo: self, Styles: previewOpts("unicode").Styles})
	for group, want := range map[string]string{
		dev.GroupCloses: "closed one", dev.GroupLinked: "linked one",
		dev.GroupMentions: "mention one", dev.GroupReferencedBy: "referenced one",
	} {
		got := ansi.Strip(HeaderPreview(rows.Groups[group], previewOpts("unicode")))
		if !strings.Contains(got, want) || strings.Count(got, "\n") != 0 {
			t.Errorf("%s preview = %q, want only %q", group, got, want)
		}
	}
}

// fakeReader counts its reads. A read of an issue or pull request fails with
// err, or with the context's when honorCtx is set and it is canceled.
type fakeReader struct {
	cached   bool
	err      error
	honorCtx bool
	issues   int
	pulls    int
	sha      string
}

func (f *fakeReader) CachedIssue(t core.Target) (core.IssuePreview, bool) {
	return core.IssuePreview{Reference: issue(self, t.Number, "cached", core.StateOpen)}, f.cached
}

func (f *fakeReader) Issue(ctx context.Context, t core.Target) (core.IssuePreview, error) {
	f.issues++
	if f.honorCtx && ctx.Err() != nil {
		return core.IssuePreview{}, ctx.Err()
	}
	return core.IssuePreview{Reference: issue(self, t.Number, "read", core.StateOpen), Body: "body"}, f.err
}

func (f *fakeReader) CachedPull(core.Target) (core.PullPreview, bool) {
	return core.PullPreview{}, false
}

func (f *fakeReader) Pull(_ context.Context, t core.Target) (core.PullPreview, error) {
	f.pulls++
	return core.PullPreview{Reference: pull(t.Number, "pull", core.StateOpen, false), HeadSHA: f.sha}, f.err
}

func (f *fakeReader) CachedComments(core.Target, string) (core.Page[core.Comment], bool) {
	return core.Page[core.Comment]{}, false
}

func (f *fakeReader) Comments(context.Context, core.Target, string) (core.Page[core.Comment], error) {
	return core.Page[core.Comment]{}, nil
}

type fakeCommits struct{ shas []string }

func (f *fakeCommits) CachedCommits(core.Target, string) (core.PullCommits, bool) {
	return core.PullCommits{}, false
}

func (f *fakeCommits) Commits(_ context.Context, _ core.Target, sha string) (core.PullCommits, error) {
	f.shas = append(f.shas, sha)
	return core.PullCommits{Commits: []core.PullCommit{{}}, Capped: true}, nil
}

func issueT(n int) core.Target { return core.Target{Repo: self, Number: n, Kind: core.KindIssue} }
func pullT() core.Target       { return core.Target{Repo: self, Number: 5, Kind: core.KindPull} }

// run plays a read and hands its message to the store, returning what the
// store starts next.
func run(s *Store, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return s.Update(cmd())
}

func TestEnsureNeedsMinusHave(t *testing.T) {
	f := &fakeReader{}
	s := New(WithReader(f))
	s.Seed(core.ItemFromIssue(core.IssuePreview{Reference: issue(self, 1, "x", core.StateOpen)}))
	if s.Ensure(issueT(1), core.FieldHead|core.FieldLabels) != nil {
		t.Error("parts that are held were read")
	}
	cmd := s.Ensure(issueT(2), core.FieldHead|core.FieldBlockers)
	if cmd == nil {
		t.Fatal("no read for a missing part")
	}
	run(s, cmd)
	if got := s.Get(issueT(2)); got.Blockers.Loaded != true || f.issues != 1 {
		t.Errorf("blockers loaded = %v, reads = %d", got.Blockers.Loaded, f.issues)
	}
}

func TestEnsureCachedReadSkipsIO(t *testing.T) {
	f := &fakeReader{cached: true}
	s := New(WithReader(f))
	if s.Ensure(issueT(1), issueFields) != nil || f.issues != 0 {
		t.Error("a cached read started a read")
	}
	if s.Get(issueT(1)).Head.Value.Title != "cached" || s.Version() == 0 {
		t.Error("the cached read was not merged")
	}
}

func TestEnsureOneReadInFlight(t *testing.T) {
	f := &fakeReader{}
	s := New(WithReader(f))
	cmd := s.Ensure(issueT(1), issueFields)
	if cmd == nil || s.Ensure(issueT(1), issueFields) != nil {
		t.Fatal("a second Ensure started a second read")
	}
	if !s.Loading(issueT(1), core.FieldBody) {
		t.Error("not loading while the read is out")
	}
	msg := cmd()
	if !s.Handles(msg) || s.Handles(tea.KeyPressMsg{}) {
		t.Error("Handles is wrong")
	}
	// A message of an earlier generation leaves the read of the new one alone.
	s.Restart(context.Background())
	if s.Ensure(issueT(1), issueFields) == nil || !s.Loading(issueT(1), core.FieldBody) {
		t.Fatal("no new read after Restart")
	}
	s.Update(msg)
	if !s.Loading(issueT(1), core.FieldBody) {
		t.Error("a stale message cleared the read of the new generation")
	}
	if f.issues != 1 {
		t.Errorf("reads = %d, want 1", f.issues)
	}
}

func TestCommitsAfterPull(t *testing.T) {
	f, c := &fakeReader{sha: "abc"}, &fakeCommits{}
	s := New(WithReader(f), WithCommits(c))
	cmd := s.Ensure(pullT(), pullFields|core.FieldCommits)
	if cmd == nil || len(c.shas) != 0 {
		t.Fatal("the commits were read before the pull")
	}
	next := run(s, cmd)
	if next == nil {
		t.Fatal("the pull landing did not start the commits")
	}
	run(s, next)
	got := s.Get(pullT())
	if len(c.shas) != 1 || c.shas[0] != "abc" || !got.Commits.Loaded || !got.Commits.Value.Capped {
		t.Errorf("shas = %v, commits = %+v", c.shas, got.Commits)
	}
}

func TestCommitsHiddenWithoutReader(t *testing.T) {
	s := New(WithReader(&fakeReader{sha: "abc"}))
	run(s, s.Ensure(pullT(), pullFields|core.FieldCommits))
	if s.Failed(pullT(), core.FieldCommits) || s.Loading(pullT(), core.FieldCommits) {
		t.Error("a missing commits reader counted as a failure")
	}
}

func TestRestartDropsCanceledRead(t *testing.T) {
	f := &fakeReader{honorCtx: true}
	s := New(WithReader(f))
	cmd := s.Ensure(issueT(1), issueFields)
	s.Restart(context.Background())
	run(s, cmd)
	if s.Failed(issueT(1), issueFields) {
		t.Error("a canceled read failed")
	}
	if s.Ensure(issueT(1), issueFields) == nil {
		t.Error("no new read after Restart")
	}
}

func TestLateSuccessMerges(t *testing.T) {
	s := New(WithReader(&fakeReader{}))
	cmd := s.Ensure(issueT(1), issueFields)
	s.Restart(context.Background())
	run(s, cmd)
	if !s.Get(issueT(1)).Body.Loaded {
		t.Error("a late success was dropped")
	}
}

func TestRetry(t *testing.T) {
	s := New(WithReader(&fakeReader{err: errors.New("boom")}))
	run(s, s.Ensure(issueT(1), issueFields))
	if !s.Failed(issueT(1), core.FieldBody) || s.Ensure(issueT(1), issueFields) != nil {
		t.Error("a failed read was repeated before Retry")
	}
	s.Retry()
	if s.Ensure(issueT(1), issueFields) == nil {
		t.Error("Retry did not allow another read")
	}
}

func TestEviction(t *testing.T) {
	s := New(WithReader(&fakeReader{}), WithCapacity(2))
	s.Seed(core.ItemFromReference(issue(self, 1, "one", core.StateOpen)))
	s.Ensure(issueT(1), core.FieldBody) // a read out keeps its item
	s.Seed(core.ItemFromIssue(core.IssuePreview{Reference: issue(self, 2, "two", core.StateOpen)}))
	s.Seed(core.ItemFromIssue(core.IssuePreview{Reference: issue(self, 3, "three", core.StateOpen)}))
	if s.Get(issueT(1)).Target.Number != 1 {
		t.Error("an item with a read out was evicted")
	}
	if s.Get(issueT(2)).Head.Loaded {
		t.Error("the oldest idle item was kept")
	}
	if !s.Get(issueT(3)).Head.Loaded {
		t.Error("the newest item was evicted")
	}
}

func TestSeedNewerDropsStale(t *testing.T) {
	s := New()
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	old := core.ItemFromIssue(core.IssuePreview{Reference: issue(self, 1, "x", core.StateOpen), UpdatedAt: at, Body: "old"})
	s.Seed(old)
	same := core.ItemPreview{Target: issueT(1), Head: old.Head}
	s.Seed(same)
	if !s.Get(issueT(1)).Body.Loaded {
		t.Error("the same update time dropped the body")
	}
	newer := core.ItemFromReference(issue(self, 1, "x", core.StateOpen))
	newer.Head = core.Known(core.ItemHead{Title: "x", UpdatedAt: at.Add(time.Hour)})
	s.Seed(newer)
	got := s.Get(issueT(1))
	if got.Body.Loaded || !got.Head.Loaded {
		t.Errorf("a newer head kept the body: %+v", got.Has())
	}
}

func TestAutoFetchOff(t *testing.T) {
	f := &fakeReader{}
	prov := func(t core.Target) (core.ItemPreview, bool) {
		return core.ItemPreview{Target: t, Body: core.Known("from a provider")}, true
	}
	s := New(WithReader(f), AutoFetch(false), WithProvider(prov))
	if s.Ensure(issueT(1), issueFields) != nil || f.issues != 0 {
		t.Error("AutoFetch(false) started a read")
	}
	if s.Get(issueT(1)).Body.Value != "from a provider" {
		t.Error("the provider was not asked")
	}
}

func TestDrawerRows(t *testing.T) {
	o := previewOpts("unicode")
	f := &fakeReader{}
	d := NewDrawer(New(WithReader(f)))
	it := dev.Item{Kind: dev.Issue, Ref: issue(self, 1, "x", core.StateOpen)}
	cmd := d.Show(it)
	if cmd == nil {
		t.Fatal("no read for an uncached preview")
	}
	if d.Show(it) != nil {
		t.Error("a read already out was asked for again")
	}
	if got := ansi.Strip(d.View(Row{Key: "a", Item: it}, o)); !strings.Contains(got, "loading") {
		t.Errorf("view before the read = %q", got)
	}
	d.Update(cmd())
	if got := ansi.Strip(d.View(Row{Key: "a", Item: it}, o)); !strings.Contains(got, "read") {
		t.Errorf("view after the read = %q", got)
	}
	for _, k := range []dev.Kind{dev.More, dev.None} {
		if got := ansi.Strip(d.View(Row{Key: "m", Item: dev.Item{Kind: k}}, o)); strings.Contains(got, "loading") {
			t.Errorf("a row of kind %v shows %q", k, got)
		}
	}
	skip := it
	skip.Ref.Problem = "gone"
	if NewDrawer(New(WithReader(f))).Show(skip) != nil {
		t.Error("an item with a problem was read")
	}
}
