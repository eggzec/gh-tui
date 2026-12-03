package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/itempreview"
)

func TestIssueHitShowsTheItemPreview(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 140, 30)
	typeText(t, s, "tea")
	press(t, s, "esc", "2")
	if !s.itemOn {
		t.Fatalf("an issue hit should show the item preview:\n%s", screen(s))
	}
	for _, want := range []string{"charmbracelet/bubbletea#1203", "octocat", "bug", "help wanted", "updated"} {
		if !strings.Contains(screen(s), want) {
			t.Errorf("the item preview lacks %q:\n%s", want, screen(s))
		}
	}
}

func TestItemPreviewMarksTheQueryTerms(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 140, 30)
	typeText(t, s, "tea")
	press(t, s, "esc", "2")
	if got := s.item.Pager().Matches(); got == 0 {
		t.Errorf("the item preview marks no term of %q:\n%s", s.text, screen(s))
	}
}

func TestLeavingAnIssueReturnsToThePager(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 140, 30)
	typeText(t, s, "tea")
	press(t, s, "esc", "2")
	if !s.itemOn {
		t.Fatal("the issue should show the item preview")
	}
	press(t, s, "1")
	if s.itemOn {
		t.Errorf("a repository hit should use the pager again:\n%s", screen(s))
	}
	if s.activePager() != s.pv.Pager() {
		t.Error("the help should list the keys of the pager of the repository")
	}
}

// fakeItems reads issues and pull requests for the item preview.
type fakeItems struct {
	mu    sync.Mutex
	body  string
	calls int
	// failFirst makes the first read of an issue fail.
	failFirst bool
	ctxs      []context.Context
}

func (f *fakeItems) CachedIssue(core.Target) (core.IssuePreview, bool) {
	return core.IssuePreview{}, false
}

func (f *fakeItems) Issue(ctx context.Context, t core.Target) (core.IssuePreview, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	f.ctxs = append(f.ctxs, ctx)
	f.mu.Unlock()
	if f.failFirst && n == 1 {
		return core.IssuePreview{}, errors.New("boom")
	}
	// A read older than the seeded head is dropped and asked for again, so the
	// fake answers with a later update than any hit has.
	return core.IssuePreview{Target: t, Title: "Terminal tea renders twice after resize", State: core.StateOpen, Author: "octocat", UpdatedAt: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC), Body: f.body}, nil
}

func (f *fakeItems) CachedPull(core.Target) (core.PullPreview, bool) {
	return core.PullPreview{}, false
}

func (f *fakeItems) Pull(_ context.Context, t core.Target) (core.PullPreview, error) {
	return core.PullPreview{Target: t, Title: "Tea: render only the cells that changed", State: core.StateOpen}, nil
}

func (f *fakeItems) CachedComments(core.Target, string) (core.Page[core.Comment], bool) {
	return core.Page[core.Comment]{}, false
}

func (f *fakeItems) Comments(context.Context, core.Target, string) (core.Page[core.Comment], error) {
	return core.Page[core.Comment]{}, nil
}

func (f *fakeItems) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeRefs lists one pull request that refers to the issue.
type fakeRefs struct{}

func (fakeRefs) ReferencingPulls(_ context.Context, t core.Target, _ time.Time) ([]core.Reference, error) {
	return []core.Reference{{Target: core.Target{Repo: t.Repo, Number: 77, Kind: core.KindPull}, Title: "Fix the resize flicker", State: core.StateOpen}}, nil
}

// longBody is a body taller than the preview.
func longBody() string {
	var b strings.Builder
	for i := range 80 {
		fmt.Fprintf(&b, "line %d of the issue\n\n", i)
	}
	return b.String()
}

// itemSection is a page on the issue hit, whose reads come from items.
func itemSection(t *testing.T, items *fakeItems, opts ...itempreview.Option) *Section {
	t.Helper()
	opts = append([]itempreview.Option{itempreview.WithReader(items)}, opts...)
	s := newSection(t, newFake(), 140, 30, WithItemPreview(opts...))
	typeText(t, s, "tea")
	press(t, s, "esc", "2")
	if !s.itemOn {
		t.Fatalf("an issue hit should show the item preview:\n%s", screen(s))
	}
	return s
}

func TestItemPreviewScrollsFromTheResults(t *testing.T) {
	s := itemSection(t, &fakeItems{body: longBody()})
	start, pvStart := s.item.Position(), s.pv.Pager().Position()
	press(t, s, "J")
	moved := s.item.Position()
	if moved == start {
		t.Fatalf("J should scroll the item preview:\n%s", screen(s))
	}
	press(t, s, "K")
	if got := s.item.Position(); got != start {
		t.Errorf("K should scroll the item preview back: %v, want %v", got, start)
	}
	if s.pv.Pager().Position() != pvStart {
		t.Error("the pager of the other hits should not move")
	}
}

func TestItemPreviewTakesTheKeysWhenFocused(t *testing.T) {
	s := itemSection(t, &fakeItems{body: longBody()})
	press(t, s, "tab")
	start, pvStart := s.item.Position(), s.pv.Pager().Position()
	press(t, s, "j")
	if s.item.Position() == start {
		t.Errorf("j should scroll the item preview:\n%s", screen(s))
	}
	if got := s.pv.Pager().Position(); got != pvStart {
		t.Errorf("the pager of the other hits moved to %+v", got)
	}
}

func TestItemPreviewShowsWhatTheStoreReads(t *testing.T) {
	s := itemSection(t, &fakeItems{body: "A body"}, itempreview.WithReferences(fakeRefs{}))
	if !strings.Contains(screen(s), "Fix the resize flicker") {
		t.Errorf("the reference the store read is not shown:\n%s", screen(s))
	}
}

func TestItemPreviewCountsTheMatchesOfTheBody(t *testing.T) {
	var b strings.Builder
	for range 6 {
		b.WriteString("tea in the body\n\n")
	}
	s := itemSection(t, &fakeItems{body: b.String()})
	// The six lines of the body, and the title.
	n := s.item.Pager().Matches()
	if n < 7 {
		t.Fatalf("the loaded item should hold at least 7 matches, got %d:\n%s", n, screen(s))
	}
	if want := fmt.Sprintf("match 1/%d", n); !strings.Contains(screen(s), want) {
		t.Errorf("the footer should read %q:\n%s", want, screen(s))
	}
}

func TestRefreshReadsTheItemAgain(t *testing.T) {
	items := &fakeItems{body: "A body", failFirst: true}
	s := itemSection(t, items)
	if strings.Contains(screen(s), "A body") {
		t.Fatalf("the first read fails:\n%s", screen(s))
	}
	before := items.count()
	press(t, s, "r")
	if items.count() <= before {
		t.Error("refresh should read the item again")
	}
	if !strings.Contains(screen(s), "A body") {
		t.Errorf("the second read should show:\n%s", screen(s))
	}
}

func TestNewQueryCancelsTheItemRead(t *testing.T) {
	items := &fakeItems{body: "A body"}
	s := itemSection(t, items)
	items.mu.Lock()
	ctx := items.ctxs[0]
	items.mu.Unlock()
	if ctx.Err() != nil {
		t.Fatal("the read should run while its query is the one shown")
	}
	typeText(t, s, "s")
	if ctx.Err() == nil {
		t.Error("a new query should cancel the reads of the old one")
	}
}

func TestPullHitSeedsTheStoreFromTheHit(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 140, 30)
	typeText(t, s, "tea")
	press(t, s, "esc", "3")
	if !s.itemOn {
		t.Fatalf("a pull request hit should show the item preview:\n%s", screen(s))
	}
	if !strings.Contains(screen(s), "Tea: render only the cells") {
		t.Errorf("the pull request's title is not shown:\n%s", screen(s))
	}
	if !isItem(core.SearchHit{Kind: core.SearchPulls}) || isItem(core.SearchHit{Kind: core.SearchRepos}) {
		t.Error("isItem should be true for issues and pull requests only")
	}
}
