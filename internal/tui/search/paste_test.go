package search

import (
	"reflect"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// A paste goes into the query as one line, as typing does, and is dropped
// anywhere else.
func TestPasteIntoQuery(t *testing.T) {
	tests := []struct {
		name   string
		typing bool
		before string
		paste  string
		want   string
	}{
		{"single line", true, "", "user:octocat", "user:octocat"},
		{"inserts at the cursor end", true, "go ", "cli", "go cli"},
		{"multi line", true, "", "one\ntwo\r\nthree", "one two  three"},
		{"trailing newline", true, "", "tea\n", "tea"},
		{"trailing whitespace", true, "", "tea\t\n", "tea"},
		{"control characters", true, "", "a\x1bb\x00c", "abc"},
		{"empty", true, "keep", "", "keep"},
		{"only newlines", true, "keep", "\n\n", "keep"},
		{"not typing", false, "keep", "pasted", "keep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newFake()
			s := newSection(t, svc, 120, 30)
			if tt.before != "" {
				typeOnly(t, s, tt.before)
			} else if tt.typing {
				press(t, s, "/")
			}
			if !tt.typing {
				press(t, s, "esc")
			}
			run(t, s, s.Update(tea.PasteMsg{Content: tt.paste}))
			if got := s.input.Value(); got != tt.want {
				t.Errorf("the query is %q, want %q", got, tt.want)
			}
			if n, code := svc.stats(); n != 0 || code != 0 {
				t.Errorf("%d searches and %d code searches from a paste, want none", n, code)
			}
			if tt.typing && !s.typing {
				t.Error("the query stopped typing")
			}
		})
	}
}

// A paste goes in at the cursor, whole characters of any width included.
func TestPasteAtCursor(t *testing.T) {
	tests := []struct {
		name, before, paste, want string
	}{
		{"ascii", "ac", "b", "abc"},
		{"multi-byte", "ab", "é中😀", "aé中😀b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSection(t, newFake(), 120, 30)
			typeOnly(t, s, tt.before)
			press(t, s, "left")
			run(t, s, s.Update(tea.PasteMsg{Content: tt.paste}))
			if got := s.input.Value(); got != tt.want {
				t.Errorf("the query is %q, want %q", got, tt.want)
			}
		})
	}
}

// A paste into the quick filter of the results reaches its prompt.
func TestPasteIntoResultsFilter(t *testing.T) {
	svc := newFake()
	s := newSection(t, svc, 120, 30)
	typeText(t, s, "tea")
	press(t, s, "&")
	l, _ := s.visibleHits()
	if !l.feed.Capturing() {
		t.Fatal("the quick filter prompt is not open")
	}
	run(t, s, s.Update(tea.PasteMsg{Content: svc.repos[0].Repo.Ref.String()}))
	press(t, s, "enter")
	if shown := l.feed.Shown(); shown == 0 || shown >= l.feed.Loaded() {
		t.Errorf("the filter keeps %d of %d rows after a paste, want some but not all", shown, l.feed.Loaded())
	}
	if got := s.input.Value(); got != "tea" {
		t.Errorf("the query is %q, want it left as tea", got)
	}
}

// Only the messages the text input sends itself count as its own.
func TestFromInput(t *testing.T) {
	if fromInput(tea.PasteMsg{Content: "x"}) || fromInput(spinner.TickMsg{}) || fromInput(nil) {
		t.Error("fromInput is true for a message the input did not send")
	}
}

// A paste leaves the same completion as the same text typed.
func TestPasteRefreshesCompletion(t *testing.T) {
	const text = "language:g"
	typed := newSection(t, newFake(), 120, 30)
	typeOnly(t, typed, text)
	pasted := newSection(t, newFake(), 120, 30)
	press(t, pasted, "/")
	run(t, pasted, pasted.Update(tea.PasteMsg{Content: text}))
	if !reflect.DeepEqual(typed.comp, pasted.comp) {
		t.Errorf("completion after a paste is %+v, want %+v as typed", pasted.comp, typed.comp)
	}
	if typed.comp.line != text {
		t.Errorf("completion line is %q, want %q", typed.comp.line, text)
	}
}
