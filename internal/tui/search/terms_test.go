package search

import (
	"slices"
	"strings"
	"testing"
)

func TestQueryTerms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, q string
		want    []string
	}{
		{"words", "sad dumb driver", []string{"sad", "dumb", "driver"}},
		{"phrase", `"little ai" driver`, []string{"little ai", "driver"}},
		{"qualifiers dropped", "crash is:open repo:a/b language:go", []string{"crash"}},
		{"quoted qualifier value", `label:"good first issue" crash`, []string{"crash"}},
		{"negated qualifier", "-label:bug crash", []string{"crash"}},
		{"qualifier amid words", "a is:open b", []string{"a", "b"}},
		{"unclosed quote", `crash "half`, []string{"crash", "half"}},
		{"empty", "", nil},
		{"spaces", "   ", nil},
		{"only qualifiers", "is:open repo:x/y -label:z", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := queryTerms(tt.q); !slices.Equal(got, tt.want) {
				t.Errorf("queryTerms(%q) = %q, want %q", tt.q, got, tt.want)
			}
		})
	}
}

func TestPreviewMissIsQuiet(t *testing.T) {
	t.Parallel()
	s := newSection(t, newFake(), 140, 40)
	s.pv.SetContent("#850", "A summary of the issue.\nIt is about something else.")
	s.pv.SetSearchAny(queryTerms("I am a sad, dumb little AI driver is:open")...)
	if got := s.pv.Note(); strings.Contains(got, "Pattern not found") {
		t.Errorf("note = %q, want no failed-search note", got)
	}
	s.pv.SetSearchAny(queryTerms("SUMMARY is:open")...)
	if s.pv.Matches() != 1 {
		t.Errorf("matches = %d, want 1 for a word in another case", s.pv.Matches())
	}
}
