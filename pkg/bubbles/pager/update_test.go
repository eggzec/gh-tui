package pager

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"

	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
)

func TestScroll(t *testing.T) {
	// 100 lines in a window of 10 rows and the status line.
	tests := []struct {
		name    string
		keys    []string
		wantTop int
	}{
		{name: "down", keys: []string{"j"}, wantTop: 1},
		{name: "down arrow", keys: []string{"down", "down"}, wantTop: 2},
		{name: "up at the top", keys: []string{"k", "up"}, wantTop: 0},
		{name: "up", keys: []string{"j", "j", "k"}, wantTop: 1},
		{name: "page down", keys: []string{"ctrl+f"}, wantTop: 10},
		{name: "space", keys: []string{"space", "space"}, wantTop: 20},
		{name: "pgdown", keys: []string{"pgdown"}, wantTop: 10},
		{name: "page up", keys: []string{"ctrl+f", "ctrl+f", "b"}, wantTop: 10},
		{name: "pgup", keys: []string{"ctrl+f", "pgup"}, wantTop: 0},
		{name: "half page down", keys: []string{"ctrl+d"}, wantTop: 5},
		{name: "half page up", keys: []string{"ctrl+d", "ctrl+d", "ctrl+u"}, wantTop: 5},
		{name: "ctrl+b", keys: []string{"ctrl+f", "ctrl+f", "ctrl+b"}, wantTop: 10},
		{name: "end", keys: []string{"G"}, wantTop: 90},
		{name: "end key", keys: []string{"end"}, wantTop: 90},
		{name: "home", keys: []string{"G", "g"}, wantTop: 0},
		{name: "home key", keys: []string{"ctrl+f", "home"}, wantTop: 0},
		{name: "down stops at the end", keys: slices.Repeat([]string{"ctrl+f"}, 20), wantTop: 90},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
			m, _ = keys(t, m, tt.keys...)
			if m.top != tt.wantTop {
				t.Errorf("top = %d, want %d", m.top, tt.wantTop)
			}
		})
	}
}

func TestScrollShortContent(t *testing.T) {
	m := open(t, "lines.txt", numbered(3), WithSize(40, 11))
	for _, k := range []string{"j", "ctrl+f", "G", "ctrl+d"} {
		if m, _ = keys(t, m, k); m.top != 0 {
			t.Errorf("after %s top = %d, want 0", k, m.top)
		}
	}
}

func TestScrollWrapped(t *testing.T) {
	// Every line takes three rows of 10 columns.
	text := strings.Repeat(strings.Repeat("abcdefghij", 3)+"\n", 10)
	m := open(t, "a.txt", text, WithSize(10, 5), WithLineNumbers(false), WithWrap(true))
	tests := []struct {
		keys             []string
		wantTop, wantRow int
	}{
		{keys: []string{"j"}, wantTop: 0, wantRow: 1},
		{keys: []string{"j", "j", "j"}, wantTop: 1, wantRow: 0},
		{keys: []string{"j", "j", "j", "k"}, wantTop: 0, wantRow: 2},
		{keys: []string{"ctrl+f"}, wantTop: 1, wantRow: 1},
		// 30 rows and a window of 4 end at the second row of line 9.
		{keys: []string{"G"}, wantTop: 8, wantRow: 2},
		{keys: []string{"G", "ctrl+f"}, wantTop: 8, wantRow: 2},
		{keys: []string{"G", "g"}, wantTop: 0, wantRow: 0},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.keys, " "), func(t *testing.T) {
			got, _ := keys(t, m, tt.keys...)
			if got.top != tt.wantTop || got.row != tt.wantRow {
				t.Errorf("at %d:%d, want %d:%d", got.top, got.row, tt.wantTop, tt.wantRow)
			}
		})
	}
}

func TestScrollSideways(t *testing.T) {
	long := strings.Repeat("0123456789", 5) // 50 columns
	m := open(t, "a.txt", long+"\nshort\n", WithSize(20, 4), WithLineNumbers(false))
	m, _ = keys(t, m, "l")
	if m.left != 5 {
		t.Errorf("left = %d, want 5", m.left)
	}
	m, _ = keys(t, m, "right", "l", "l", "l", "l", "l", "l", "l")
	if m.left != 30 {
		t.Errorf("left = %d, want 30: the long line ends at the edge", m.left)
	}
	m, _ = keys(t, m, "h", "left")
	if m.left != 20 {
		t.Errorf("left = %d, want 20", m.left)
	}
	m, _ = keys(t, m, "-", "S")
	if m.left != 0 || !m.Wrap() {
		t.Errorf("wrap = %v, left = %d; want wrapped from column 0", m.Wrap(), m.left)
	}
	m, _ = keys(t, m, "l")
	if m.left != 0 {
		t.Errorf("left = %d while wrapped, want 0", m.left)
	}
}

func TestSearch(t *testing.T) {
	text := "Apple pie\nbanana\napple and apple\ncherry\n"
	tests := []struct {
		name        string
		query       string
		wantMatches int
		wantCur     int
		wantTop     int
	}{
		{name: "lower case ignores case", query: "apple", wantMatches: 3},
		{name: "capitals match case", query: "Apple", wantMatches: 1},
		{name: "patterns are regexps", query: "a.d", wantMatches: 1, wantTop: 2},
		// The window of two rows ends at the last line.
		{name: "jumps down to the match", query: "cherry", wantMatches: 1, wantTop: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t, "fruit.txt", text, WithSize(20, 3))
			m, _ = keys(t, m, "/")
			m = typeText(t, m, tt.query)
			m, _ = keys(t, m, "enter")
			if m.Capturing() {
				t.Error("still capturing after enter")
			}
			if m.Query() != tt.query || m.Matches() != tt.wantMatches {
				t.Errorf("query %q with %d matches, want %q with %d",
					m.Query(), m.Matches(), tt.query, tt.wantMatches)
			}
			if m.search.cur != tt.wantCur || m.top != tt.wantTop {
				t.Errorf("match %d at top %d, want %d at %d", m.search.cur, m.top, tt.wantCur, tt.wantTop)
			}
			if got := m.KeyMap().Next.Enabled(); got != (tt.wantMatches > 0) {
				t.Errorf("next enabled = %v with %d matches", got, tt.wantMatches)
			}
		})
	}
}

func TestSetSearch(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m, _ = keys(t, m, "G")
	m.SetSearch("line x ")
	if m.Capturing() || m.Query() != "line x " || m.Matches() != 15 {
		t.Fatalf("query %q with %d matches, capturing %v; want 15 of %q", m.Query(), m.Matches(), m.Capturing(), "line x ")
	}
	// The first match, on line 2, not the first after the window.
	if m.search.cur != 0 || m.top != 0 {
		t.Errorf("match %d at top %d, want the first at the top", m.search.cur, m.top)
	}
	if m, _ = keys(t, m, "n"); m.search.cur != 1 {
		t.Errorf("n went to match %d, want 1", m.search.cur)
	}
	m.SetSearch("")
	if m.Query() != "" || m.KeyMap().Next.Enabled() {
		t.Error("an empty query should clear the search")
	}
	m.SetContent("other.txt", "text")
	if m.Query() != "" {
		t.Error("new content should clear the search")
	}
}

func TestSetSearchAnySmartCasePerTerm(t *testing.T) {
	text := "Alpha\nalpha\nALPHA\nbeta\nBeta"
	m := open(t, "words.txt", text, WithSize(40, 11))
	m.SetSearchAny("alpha")
	if m.Matches() != 3 {
		t.Errorf("a lowercase term: %d matches, want 3 in either case", m.Matches())
	}
	m = open(t, "words.txt", text, WithSize(40, 11))
	m.SetSearchAny("Alpha")
	if m.Matches() != 1 {
		t.Errorf("a term with a capital: %d matches, want 1 in that case only", m.Matches())
	}
	m = open(t, "words.txt", text, WithSize(40, 11))
	m.SetSearchAny("Alpha", "beta")
	if m.Matches() != 3 {
		t.Errorf("mixed terms: %d matches, want 3 (Alpha exact, beta either case)", m.Matches())
	}
}

func TestSetSearchMissIsQuiet(t *testing.T) {
	m := open(t, "lines.txt", numbered(20), WithSize(40, 11))
	m.SetSearch("kiwi")
	if m.Note() != noteNoMatch || !m.flashInfo || m.Query() != "" {
		t.Errorf("note %q (info %v), query %q; want the quiet note and no search", m.Note(), m.flashInfo, m.Query())
	}
	m.SetSearch("LINE")
	if m.Matches() != 0 {
		t.Error("a term with a capital should match only that case")
	}
	m = open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m.SetSearchAny("kiwi", "line x ")
	if m.Matches() != 15 {
		t.Errorf("any of the terms: %d matches, want 15", m.Matches())
	}
	// A typed search that finds nothing still fails loudly.
	m = open(t, "lines.txt", numbered(20), WithSize(40, 11))
	m, _ = keys(t, m, "/")
	m = typeText(t, m, "kiwi")
	m, _ = keys(t, m, "enter")
	if m.Note() != noteNotFound || m.flashInfo {
		t.Errorf("typed miss note %q (info %v), want %q", m.Note(), m.flashInfo, noteNotFound)
	}
}

func TestSetSearchStaysAutomaticOverAResize(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m.SetSearch("line x ")
	m.SetSize(60, 11)
	if !m.search.auto || m.Matches() == 0 {
		t.Fatalf("auto %v with %d matches after a resize", m.search.auto, m.Matches())
	}
	m.SetSize(30, 11)
	if !m.search.auto {
		t.Fatal("search lost its automatic mark")
	}
}

func TestSearchSteps(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m, _ = keys(t, m, "/")
	m = typeText(t, m, "line x ")
	m, _ = keys(t, m, "enter")
	// "line x " is on lines 2, 9, 16, …, 100: 15 of them.
	if m.Matches() != 15 {
		t.Fatalf("%d matches, want 15", m.Matches())
	}
	steps := []struct {
		key              string
		wantCur, wantTop int
	}{
		// Line 16 is in the window already, so it doesn't scroll.
		{key: "n", wantCur: 1, wantTop: 0},
		{key: "n", wantCur: 2, wantTop: 15},
		{key: "N", wantCur: 1, wantTop: 1 + 7},
		{key: "N", wantCur: 0, wantTop: 1},
		{key: "N", wantCur: 14, wantTop: 90},
		{key: "n", wantCur: 0, wantTop: 1},
	}
	for _, s := range steps {
		m, _ = keys(t, m, s.key)
		if m.search.cur != s.wantCur || m.top != s.wantTop {
			t.Fatalf("after %s: match %d at top %d, want %d at %d",
				s.key, m.search.cur, m.top, s.wantCur, s.wantTop)
		}
	}
}

func TestSearchScrollsSideways(t *testing.T) {
	text := strings.Repeat("x", 100) + "needle\n"
	m := open(t, "a.txt", text, WithSize(20, 3), WithLineNumbers(false))
	m, _ = keys(t, m, "/")
	m = typeText(t, m, "needle")
	m, _ = keys(t, m, "enter")
	if m.left != 95 {
		t.Errorf("left = %d, want 95", m.left)
	}
	if !strings.Contains(plain(m), "needle") {
		t.Errorf("the match isn't in view:\n%s", plain(m))
	}
}

func TestSearchInputCapturesKeys(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m, _ = keys(t, m, "/")
	if !m.Capturing() {
		t.Fatal("/ didn't open the search input")
	}
	m, msg := keys(t, m, "j", "q", "G")
	if m.top != 0 || msg != nil {
		t.Errorf("keys leaked out of the input: top %d, msg %v", m.top, msg)
	}
	if got := m.prompt.Value(); got != "jqG" {
		t.Errorf("input = %q, want %q", got, "jqG")
	}
	if got := m.ShortHelp(); len(got) != 2 {
		t.Errorf("help while searching has %d keys, want enter and esc", len(got))
	}
	m, msg = keys(t, m, "esc")
	if m.Capturing() || msg != nil || m.Query() != "" {
		t.Errorf("esc: capturing %v, msg %v, query %q; want the input closed and nothing else",
			m.Capturing(), msg, m.Query())
	}
}

func TestClose(t *testing.T) {
	m := open(t, "a.txt", "apple\n", WithSize(20, 3))
	for _, k := range []string{"q", "esc"} {
		_, msg := keys(t, m, k)
		if got, ok := msg.(CloseMsg); !ok || got.ID != m.ID() {
			t.Errorf("%s sent %#v, want CloseMsg{%d}", k, msg, m.ID())
		}
	}

	// With a search shown, esc closes at once and leaves the search alone.
	m, _ = keys(t, m, "/", "a", "enter")
	_, msg := keys(t, m, "esc")
	if got, ok := msg.(CloseMsg); !ok || got.ID != m.ID() || m.Query() != "a" {
		t.Errorf("esc: msg %#v, query %q; want a close with the search kept", msg, m.Query())
	}
}

func TestBlurredIgnoresKeys(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m.Blur()
	m, msg := keys(t, m, "j", "/", "q")
	if m.top != 0 || m.Capturing() || msg != nil {
		t.Errorf("a blurred pager reacted: top %d, capturing %v, msg %v", m.top, m.Capturing(), msg)
	}
}

func TestBlurClosesSearch(t *testing.T) {
	m := open(t, "a.txt", "a\n", WithSize(20, 3))
	m, _ = keys(t, m, "/")
	m.Blur()
	if m.Capturing() {
		t.Error("blur left the search input open")
	}
}

func TestHighlight(t *testing.T) {
	m := fresh(t, WithSize(40, 5))
	cmd := m.SetContent("main.go", goSource)
	if cmd == nil {
		t.Fatal("no highlight for a Go file")
	}
	msg := cmd()

	other := fresh(t)
	if other, _ = other.Update(msg); other.spans != nil {
		t.Error("another pager took the tokens")
	}
	stale := m
	stale.SetContent("main.go", goSource)
	if stale, _ = stale.Update(msg); stale.spans != nil {
		t.Error("tokens of older content were kept")
	}
	// Blurred pagers take their tokens too.
	if m, _ = m.Update(msg); len(m.spans) != m.Lines() {
		t.Errorf("%d lines of tokens for %d lines", len(m.spans), m.Lines())
	}
}

func TestHighlightSkipped(t *testing.T) {
	tests := []struct {
		name string
		file string
		opts []Option
	}{
		{name: "unknown syntax", file: "notes"},
		{name: "plain text", file: "notes.txt"},
		{name: "over the limit", file: "main.go", opts: []Option{WithHighlightLimit(10)}},
		{name: "turned off", file: "main.go", opts: []Option{WithHighlightLimit(0)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := fresh(t, tt.opts...)
			if cmd := m.SetContent(tt.file, "just some words\n"); cmd != nil && cmd() != nil {
				t.Error("highlighted anyway")
			}
		})
	}
}

func TestHighlightCancelled(t *testing.T) {
	m := fresh(t)
	cmd := m.SetContent("main.go", strings.Repeat(goSource, 2000))
	_ = m.SetLoading("next.go")
	if msg := cmd(); msg != nil {
		t.Errorf("a cancelled highlight sent %T", msg)
	}
}

func TestStates(t *testing.T) {
	tests := []struct {
		name string
		set  func(*Model)
		want state
	}{
		{name: "new", set: func(*Model) {}, want: stateEmpty},
		{name: "loading", set: func(m *Model) { _ = m.SetLoading("a.go") }, want: stateLoading},
		{name: "failed", set: func(m *Model) { m.SetError("a.go", errors.New("boom")) }, want: stateFailed},
		{name: "binary", set: func(m *Model) { m.SetContent("a.png", "\x89PNG\x00\x01") }, want: stateBinary},
		{name: "message", set: func(m *Model) { m.SetMessage("a.bin", "Too large.") }, want: stateMessage},
		{name: "ready", set: func(m *Model) { m.SetContent("a.go", "") }, want: stateReady},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t, "old.txt", numbered(50), WithSize(20, 5))
			m, _ = keys(t, m, "ctrl+f", "/", "l", "enter")
			tt.set(&m)
			if tt.want == stateEmpty {
				return
			}
			if m.state != tt.want || m.top != 0 || m.Matches() != 0 || m.spans != nil {
				t.Errorf("state %d at top %d with %d matches; want %d, reset", m.state, m.top, m.Matches(), tt.want)
			}
		})
	}
}

func TestKeyMap(t *testing.T) {
	k := testKeys(t)
	k.Quit, k.Dismiss = key.NewBinding(key.WithKeys("x")), key.NewBinding(key.WithDisabled())
	m := open(t, "a.txt", "a\n", WithKeyMap(k), WithSize(20, 3))
	if _, msg := keys(t, m, "q"); msg != nil {
		t.Error("q closed with a key map that binds x")
	}
	if _, msg := keys(t, m, "x"); msg == nil {
		t.Error("x didn't close")
	}
	var _ tea.Msg = CloseMsg{}
}

func TestHighlightGuessesSyntax(t *testing.T) {
	m := fresh(t)
	if cmd := m.SetContent("run", "#!/bin/sh\necho hi\n"); cmd == nil {
		t.Error("a script with a shebang wasn't highlighted")
	}
}

func TestHighlightSyntax(t *testing.T) {
	const patch = "@@ -1,2 +1,2 @@\n-old line\n+new line\n context\n"
	m := fresh(t)
	cmd := m.SetContentSyntax("main.go", "diff", patch)
	if cmd == nil {
		t.Fatal("a patch named after a Go file wasn't highlighted as a diff")
	}
	if m.Name() != "main.go" {
		t.Errorf("Name() = %q, want the name given", m.Name())
	}
	m, _ = m.Update(cmd())
	if len(m.spans) != m.Lines() {
		t.Fatalf("%d lines of tokens for %d lines", len(m.spans), m.Lines())
	}
	if got := m.spans[1][0].Type; got != chroma.GenericDeleted {
		t.Errorf("the removed line is %v, want %v", got, chroma.GenericDeleted)
	}
	if cmd := m.SetContentSyntax("main.go", "no-such-syntax", patch); cmd != nil && cmd() != nil {
		t.Error("an unknown syntax was highlighted")
	}
}

func TestSpinner(t *testing.T) {
	m := fresh(t, WithSize(20, 3))
	tick := m.SetLoading("a.go")()
	m, cmd := m.Update(tick)
	if cmd == nil {
		t.Fatal("the spinner stopped while loading")
	}
	m.SetContent("a.txt", "a\n")
	if _, cmd = m.Update(cmd()); cmd != nil {
		t.Error("the spinner kept going after the content arrived")
	}
}

func TestGoToLine(t *testing.T) {
	m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
	m.GoToLine(50)
	// Ten rows of text, with line 50 a third of the way down.
	if m.top != 46 || m.mark != 49 {
		t.Errorf("top %d with mark %d, want 46 and line 50 marked", m.top, m.mark)
	}
	m.GoToLine(1000)
	if m.mark != 99 || m.top != 90 {
		t.Errorf("past the end: top %d with mark %d, want the last line", m.top, m.mark)
	}
	m.GoToLine(0)
	if m.mark != 99 {
		t.Error("line 0 moved the mark")
	}
	m.SetContent("other.txt", "text")
	if m.mark != -1 {
		t.Error("new content kept the mark")
	}
}

// The keys that once paged by half pages do nothing; b still pages up. Each
// is tried on its own, halfway down.
func TestOldPagingKeysUnbound(t *testing.T) {
	for _, k := range []string{"d", "u", "f"} {
		t.Run(k, func(t *testing.T) {
			m := open(t, "lines.txt", numbered(100), WithSize(40, 11))
			m, _ = keys(t, m, "ctrl+f", "ctrl+f")
			top := m.top
			if top == 0 {
				t.Fatal("setup did not scroll")
			}
			m, _ = keys(t, m, k)
			if m.top != top {
				t.Errorf("after %q: top = %d, want %d", k, m.top, top)
			}
		})
	}
}

// Quit and dismiss both close the pager, whichever has keys.
func TestQuitAndDismiss(t *testing.T) {
	look := lookup
	only := func(action string) func(string) []string {
		return func(a string) []string {
			if a == action {
				return nil
			}
			return look.Of(a)
		}
	}
	tests := []struct {
		name    string
		look    func(string) []string
		closes  []string
		stays   []string
		helpKey string
	}{
		{name: "both", look: look.Of, closes: []string{"q", "esc"}, helpKey: "q/esc"},
		{name: "no quit", look: only("global.quit"), closes: []string{"esc"}, stays: []string{"q"}, helpKey: "esc"},
		{name: "no dismiss", look: only("global.dismiss"), closes: []string{"q"}, stays: []string{"esc"}, helpKey: "q"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t, "a.txt", "a\n", WithKeyMap(NewKeyMap(keymap.Func(tt.look))), WithSize(20, 3))
			for _, k := range tt.closes {
				if _, msg := keys(t, m, k); msg == nil {
					t.Errorf("%s didn't close", k)
				}
			}
			for _, k := range tt.stays {
				if _, msg := keys(t, m, k); msg != nil {
					t.Errorf("%s closed, though it is unbound", k)
				}
			}
			last := m.FullHelp()[3]
			if b := last[len(last)-1]; b.Help().Key != tt.helpKey || b.Help().Desc != "close" {
				t.Errorf("help lists %q %q last, want one row %q close", b.Help().Key, b.Help().Desc, tt.helpKey)
			}
		})
	}
}

// A pager given no key map has no key bound.
func TestNoKeyMap(t *testing.T) {
	m := New(WithSize(20, 3))
	m.Focus()
	_ = m.SetContent("a.txt", strings.Repeat("a\n", 20))
	m, msg := keys(t, m, "q", "esc", "j", "/")
	if msg != nil || m.Capturing() {
		t.Errorf("a key did something: sent %v, capturing %v", msg, m.Capturing())
	}
}
