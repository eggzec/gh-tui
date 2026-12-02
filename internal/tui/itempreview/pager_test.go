package itempreview

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
)

// pagerContext is a key context that has the keys of a pager.
const pagerContext = "preview"

var pagerNow = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

// pagerReader serves an item with a body and comments of one per page.
type pagerReader struct {
	fakeReader
	body     string
	comments []core.Comment
	reads    int
	// failFirst makes the read of the first page fail, and cachedFirst has the
	// cache hold it.
	failFirst, cachedFirst bool
	// tail is what the preview holds of the last comments.
	tail []core.PreviewComment
}

var pagerLabels = []core.Label{{Name: "bug", Color: "d73a4a"}, {Name: "help wanted", Color: "008672"}}

func (r *pagerReader) Issue(_ context.Context, t core.Target) (core.IssuePreview, error) {
	return core.IssuePreview{
		Reference: issue(self, t.Number, "An issue", core.StateOpen), Body: r.body,
		Author: "ann", Labels: pagerLabels, Assignees: []string{"bob", "carol"},
		UpdatedAt: pagerNow.Add(-2 * time.Hour), Comments: r.tail, CommentsTotal: len(r.tail),
	}, nil
}

func (r *pagerReader) Pull(_ context.Context, t core.Target) (core.PullPreview, error) {
	return core.PullPreview{
		Reference: pull(t.Number, "A pull request", core.StateOpen, false), Body: r.body,
		Author: "ann", Labels: pagerLabels, Assignees: []string{"bob"},
		UpdatedAt: pagerNow.Add(-2 * time.Hour), Comments: r.tail, CommentsTotal: len(r.tail),
	}, nil
}

func (r *pagerReader) CachedComments(_ core.Target, cursor string) (core.Page[core.Comment], bool) {
	if !r.cachedFirst || cursor != "" {
		return core.Page[core.Comment]{}, false
	}
	return r.page(0), true
}

func (r *pagerReader) page(i int) core.Page[core.Comment] {
	p := core.Page[core.Comment]{Items: r.comments[i : i+1], Total: len(r.comments)}
	if i+1 < len(r.comments) {
		p.Next = strconv.Itoa(i + 1)
	}
	return p
}

// pagerCommits and pagerRefs fill the sections that the item has no other
// read for.
type pagerCommits struct{}

func (pagerCommits) CachedCommits(core.Target, string) (core.PullCommits, bool) {
	return core.PullCommits{}, false
}

func (pagerCommits) Commits(context.Context, core.Target, string) (core.PullCommits, error) {
	return core.PullCommits{Commits: []core.PullCommit{
		{OID: strings.Repeat("a", 40), Headline: "Add the thing", Author: "ann", CommittedAt: pagerNow.Add(-5 * time.Hour)},
		{OID: strings.Repeat("b", 40), Headline: "Fix the thing", Author: "ann", CommittedAt: pagerNow.Add(-4 * time.Hour)},
	}}, nil
}

type pagerRefs struct{}

func (pagerRefs) ReferencingPulls(context.Context, core.Target, time.Time) ([]core.Reference, error) {
	return []core.Reference{pull(30, "Fix the crash", core.StateOpen, false)}, nil
}

func (r *pagerReader) Comments(ctx context.Context, _ core.Target, cursor string) (core.Page[core.Comment], error) {
	r.reads++
	if ctx.Err() != nil {
		return core.Page[core.Comment]{}, ctx.Err()
	}
	if r.failFirst && cursor == "" {
		return core.Page[core.Comment]{}, errors.New("boom")
	}
	i := 0
	if cursor != "" {
		i, _ = strconv.Atoi(cursor)
	}
	p := core.Page[core.Comment]{Items: r.comments[i : i+1], Total: len(r.comments)}
	if i+1 < len(r.comments) {
		p.Next = strconv.Itoa(i + 1)
	}
	return p, nil
}

func lineBody() string {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "line %d\n\n", i)
	}
	return b.String()
}

func someComments() []core.Comment {
	at := pagerNow.Add(-3 * time.Hour)
	return []core.Comment{
		{Author: core.User{Login: "alice"}, Body: "first remark", CreatedAt: at},
		{Author: core.User{Login: "bob"}, Body: "second remark", CreatedAt: at.Add(time.Hour)},
	}
}

func newPager(r *pagerReader, set string, secs ...Section) (*Pager, *Store) {
	s := New(WithReader(r), WithCommits(pagerCommits{}), WithReferences(pagerRefs{}))
	opt := []PagerOption{WithStyles(theme(), ui.NewIcons(set))}
	if len(secs) > 0 {
		opt = append(opt, WithSections(secs...))
	}
	p := NewPager(s, config.Default().Keys, pagerContext, opt...)
	p.Focus(true)
	return p, s
}

func pagerOpts() Options {
	return Options{Repo: self, Now: pagerNow}
}

// drain plays cmd and every command that its messages start.
func drain(p *Pager, s *Store, cmd tea.Cmd) {
	for range 50 {
		if cmd == nil {
			return
		}
		cmd = step(p, s, cmd())
	}
}

// step hands msg to what takes it, and returns what that starts.
func step(p *Pager, s *Store, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var next []tea.Cmd
		for _, c := range m {
			if c != nil {
				next = append(next, step(p, s, c()))
			}
		}
		return tea.Batch(next...)
	}
	if s.Handles(msg) {
		return tea.Batch(s.Update(msg), p.Sync())
	}
	return p.Update(msg)
}

func press(action string) tea.KeyPressMsg { return keymap.ActionPress(pagerContext + "." + action) }

func TestPagerThreadStartsAtLastScreen(t *testing.T) {
	r := &pagerReader{body: lineBody(), comments: someComments()}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 10)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	if cmd := p.Sync(); cmd != nil || r.reads != 0 {
		t.Fatalf("the thread started on the first screen: %d reads", r.reads)
	}
	cmd := p.Press(press("bottom"))
	if cmd == nil {
		t.Fatal("the last screen did not start the thread")
	}
	drain(p, s, cmd)
	if r.reads != 1 {
		t.Errorf("reads = %d, want the first page only", r.reads)
	}
	// The next page is read when the reader comes to the end again.
	drain(p, s, p.Press(press("bottom")))
	if r.reads != 2 {
		t.Errorf("reads = %d, want both pages", r.reads)
	}
	p.Press(press("bottom"))
	if out := ansi.Strip(p.Draw(80, 10)); !strings.Contains(out, "bob") {
		t.Errorf("the comments are not shown at the end:\n%s", out)
	}
}

func TestPagerShortItemStartsThread(t *testing.T) {
	r := &pagerReader{body: "short", comments: someComments()}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 30)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	out := ansi.Strip(p.Draw(80, 30))
	for _, want := range []string{"2 comments", "alice", "first remark", "bob", "second remark"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestPagerPositionPerTarget(t *testing.T) {
	r := &pagerReader{body: lineBody(), comments: someComments()}
	p, s := newPager(r, "unicode")
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	p.Draw(80, 10)
	p.Scroll(true)
	p.Scroll(true)
	p.Scroll(true)
	top := p.Position().Top
	if top == 0 {
		t.Fatal("the pager did not move")
	}
	drain(p, s, p.Show(issueT(2), pagerOpts()))
	p.Draw(80, 10)
	if got := p.Position().Top; got != 0 {
		t.Errorf("another item starts at %d, want 0", got)
	}
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	p.Draw(80, 10)
	if got := p.Position().Top; got != top {
		t.Errorf("item came back at %d, want %d", got, top)
	}
}

func TestPagerShowText(t *testing.T) {
	r := &pagerReader{}
	p, _ := newPager(r, "unicode")
	p.ShowText("note", "nothing to see")
	if out := ansi.Strip(p.Draw(40, 5)); !strings.Contains(out, "nothing to see") {
		t.Errorf("text not shown:\n%s", out)
	}
	if p.Key() != "" {
		t.Errorf("Key = %q after text", p.Key())
	}
}

func TestPagerWants(t *testing.T) {
	r := &pagerReader{}
	p, _ := newPager(r, "unicode")
	for _, a := range []string{"down", "up", "find", "quick_filter"} {
		if !p.Wants(press(a)) {
			t.Errorf("%s is not wanted", a)
		}
	}
	if p.Wants(tea.KeyPressMsg{Code: 'z', Text: "z"}) {
		t.Error("an unbound key is wanted")
	}
}

func TestPagerFindAndFilter(t *testing.T) {
	r := &pagerReader{body: "needle in a haystack"}
	p, s := newPager(r, "unicode")
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	p.Draw(80, 10)
	for _, a := range []string{"find", "quick_filter"} {
		p.Press(press(a))
		if !p.Capturing() {
			t.Errorf("%s did not open a prompt", a)
		}
		p.Press(keymap.ActionPress("global.dismiss"))
	}
}

func TestPagerHighlight(t *testing.T) {
	r := &pagerReader{body: "needle in a haystack"}
	p, s := newPager(r, "unicode")
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	p.Draw(80, 10)
	drain(p, s, p.SetHighlight("needle"))
	p.Draw(80, 10)
	if p.Pager().Matches() == 0 {
		t.Error("the highlight found no match")
	}
}

func TestPagerGolden(t *testing.T) {
	for _, kind := range []string{"issue", "pull", "header"} {
		for _, set := range []string{"ascii", "nerd"} {
			for _, w := range []int{80, 120} {
				t.Run(fmt.Sprintf("%s-%s-%d", kind, set, w), func(t *testing.T) {
					r := &pagerReader{
						body:     "A **description** with `code`.\n\n- one\n- two",
						comments: someComments(),
						tail:     []core.PreviewComment{{Author: "alice", Body: "first remark", CreatedAt: pagerNow.Add(-3 * time.Hour)}},
					}
					var secs []Section
					target := issueT(7)
					switch kind {
					case "pull":
						target = pullT()
					case "header":
						secs = []Section{SecHeader}
					}
					p, s := newPager(r, set, secs...)
					p.SetSize(w, 24)
					drain(p, s, p.Show(target, pagerOpts()))
					golden.RequireEqual(t, ansi.Strip(p.Draw(w, 24)))
				})
			}
		}
	}
}

func TestPagerFailedFirstPageKeepsTail(t *testing.T) {
	r := &pagerReader{
		body: lineBody(), comments: someComments(), failFirst: true,
		tail: []core.PreviewComment{{Author: "zed", Body: "tail remark", CreatedAt: pagerNow.Add(-time.Hour)}},
	}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 10)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	p.Draw(80, 10)
	drain(p, s, p.Press(press("bottom")))
	p.Press(press("bottom"))
	out := ansi.Strip(p.Draw(80, 10))
	for _, want := range []string{"tail remark", "could not read more comments"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "loading comments") {
		t.Errorf("a failed read shows as loading:\n%s", out)
	}
}

func TestPagerStaleReadIsDropped(t *testing.T) {
	r := &pagerReader{body: lineBody(), comments: someComments()}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 10)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	old := p.Press(press("bottom"))
	if old == nil {
		t.Fatal("no read started")
	}
	drain(p, s, p.Show(issueT(2), pagerOpts()))
	// The read came back after the item was left, with a page.
	msg := commentsMsg{id: p.id, key: idOf(issueT(1)), gen: p.threads[idOf(issueT(1))].gen, page: r.page(0)}
	if !p.Handles(msg) {
		t.Fatal("the pager does not handle its own read")
	}
	p.Update(old())
	p.Update(msg)
	out := ansi.Strip(p.Draw(80, 10))
	if strings.Contains(out, "first remark") || strings.Contains(out, "alice") {
		t.Errorf("the comments of another item are drawn:\n%s", out)
	}
	if p.Key() != idOf(issueT(2)) {
		t.Errorf("shown = %q", p.Key())
	}
}

func TestPagerCachedFirstPage(t *testing.T) {
	r := &pagerReader{body: "short", comments: someComments(), cachedFirst: true}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 30)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	if r.reads != 1 {
		t.Errorf("reads = %d, want the second page only", r.reads)
	}
	out := ansi.Strip(p.Draw(80, 30))
	for _, want := range []string{"alice", "bob"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestPagerRestartResumesRead(t *testing.T) {
	r := &pagerReader{body: lineBody(), comments: someComments()}
	p, s := newPager(r, "unicode")
	p.SetSize(80, 10)
	drain(p, s, p.Show(issueT(1), pagerOpts()))
	cmd := p.Press(press("bottom"))
	if cmd == nil {
		t.Fatal("no read started")
	}
	s.Restart(context.Background())
	next := step(p, s, cmd())
	if next == nil {
		t.Fatal("the read that the restart canceled was not made again")
	}
	drain(p, s, next)
	if got := len(p.threads[idOf(issueT(1))].items); got == 0 {
		t.Error("no comments after the restart")
	}
}
