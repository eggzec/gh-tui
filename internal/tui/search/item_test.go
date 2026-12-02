package search

import (
	"strings"
	"testing"

	"github.com/eggzec/gh-tui/internal/core"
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
	if s.activePager() != &s.pv {
		t.Error("the help should list the keys of the pager of the repository")
	}
}

func TestItemPreviewScrollsFromTheResults(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 140, 30)
	typeText(t, s, "tea")
	press(t, s, "esc", "2")
	press(t, s, "J")
	if !s.itemOn {
		t.Error("J should leave the item preview on view")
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
