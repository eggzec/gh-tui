package itempreview

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/eggzec/gh-tui/internal/core"
)

var sectionNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func sectionOpts() Options {
	return Options{Repo: self, Styles: opts("ascii").Styles, Now: sectionNow, Width: 60}
}

func plainMD(src string, _ int) string { return src }

func loaded[T any](v T) core.Field[T] { return core.Field[T]{Value: v, Loaded: true} }

func itemIssue() core.ItemPreview {
	return core.ItemPreview{
		Target: core.Target{Repo: self, Number: 1, Kind: core.KindIssue},
		Head:   loaded(core.ItemHead{Title: "A bug", State: core.StateOpen, Author: "ann", UpdatedAt: sectionNow.Add(-3 * time.Hour)}),
	}
}

func joined(l []string) string { return ansi.Strip(strings.Join(l, "\n")) }

func TestSectionNeeds(t *testing.T) {
	if got := Needs(Full, false); got&core.FieldCommits != 0 || got&core.FieldReferencedBy == 0 || got&core.FieldBlockers == 0 {
		t.Errorf("issue needs = %b", got)
	}
	if got := Needs(Full, true); got&core.FieldCommits == 0 || got&core.FieldReferencedBy != 0 || got&core.FieldPull == 0 {
		t.Errorf("pull needs = %b", got)
	}
}

func TestSectionsHideEmpty(t *testing.T) {
	p := itemIssue()
	p.Body = loaded("  \n")
	p.ReferencedBy = loaded([]core.Reference(nil))
	for _, s := range []Section{SecBody, SecCommits, SecReferencedBy, SecComments} {
		if l := s.lines(p, sectionOpts(), plainMD); l != nil {
			t.Errorf("section %d = %q, want nothing", s, l)
		}
	}
	if l := SecHeader.lines(core.ItemPreview{}, sectionOpts(), plainMD); l != nil {
		t.Errorf("header of nothing = %q", l)
	}
}

func TestHeaderAssigneesUpdated(t *testing.T) {
	p := itemIssue()
	p.Assignees = loaded([]string{"bob", "cy"})
	got := joined(SecHeader.lines(p, sectionOpts(), plainMD))
	for _, want := range []string{"A bug", "assigned to bob, cy", "updated "} {
		if !strings.Contains(got, want) {
			t.Errorf("header lacks %q:\n%s", want, got)
		}
	}
}

func TestCommitsCapped(t *testing.T) {
	p := itemIssue()
	p.Target.Kind = core.KindPull
	items := make([]core.PullCommit, 0, shownCommits+3)
	for i := range shownCommits + 3 {
		items = append(items, core.PullCommit{OID: fmt.Sprintf("%040d", i), Headline: fmt.Sprintf("commit %d", i)})
	}
	p.Commits = loaded(core.CommitList{Items: items})
	got := SecCommits.lines(p, sectionOpts(), plainMD)
	// the title, the shown commits and the ellipsis row
	if len(got) != shownCommits+2 {
		t.Fatalf("lines = %d, want %d:\n%s", len(got), shownCommits+2, joined(got))
	}
	last := ansi.Strip(got[len(got)-1])
	if !strings.Contains(last, "3 more") || !strings.Contains(last, sectionOpts().Styles.Glyphs.Ellipsis) {
		t.Errorf("last row = %q", last)
	}
	if !strings.Contains(joined(got), "0000000 commit 0") {
		t.Errorf("no short oid:\n%s", joined(got))
	}
}

func TestReferencedByDedup(t *testing.T) {
	p := itemIssue()
	noRepo := core.Reference{Target: core.Target{Number: 3, Kind: core.KindPull}, Title: "Same"}
	p.ReferencedBy = loaded([]core.Reference{pull(3, "Same", core.StateOpen, false), noRepo, pull(4, "Other", core.StateOpen, false)})
	got := joined(SecReferencedBy.lines(p, sectionOpts(), plainMD))
	if n := strings.Count(got, "Same"); n != 1 {
		t.Errorf("Same shown %d times:\n%s", n, got)
	}
	if !strings.Contains(got, "Other") {
		t.Errorf("Other missing:\n%s", got)
	}
}

func TestBodyRendered(t *testing.T) {
	p := itemIssue()
	p.Body = loaded("hello\nworld")
	got := SecBody.lines(p, sectionOpts(), plainMD)
	if len(got) != 2 || got[0] != "hello" {
		t.Errorf("body = %q", got)
	}
}
