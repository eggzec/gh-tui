package search

import (
	"slices"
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
		{"punctuation trimmed", "sad, dumb. (little)", []string{"sad", "dumb", "little"}},
		{"negated word and keywords", "crash -noise OR NOT AND bug", []string{"crash", "bug"}},
		{"time and url are qualifiers", "at 12:30 http://x crash", []string{"at", "crash"}},
		{"leading colon kept", ":foo", []string{":foo"}},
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
	s.pv.Pager().SetContent("#850", "Nothing relevant here.\nA summary of the issue.")
	s.pv.Pager().SetSearchAny(queryTerms("zebra quokka is:open")...)
	if got := s.pv.Pager().Note(); got != "no match in preview" {
		t.Errorf("note = %q, want the quiet note", got)
	}
	s.pv.Pager().SetSearchAny(queryTerms("summary is:open")...)
	if s.pv.Pager().Matches() != 1 {
		t.Errorf("matches = %d, want 1 for a lowercase term", s.pv.Pager().Matches())
	}
	s.pv.Pager().SetSearchAny(queryTerms("SUMMARY is:open")...)
	if s.pv.Pager().Matches() != 0 {
		t.Errorf("matches = %d, want 0 for a term with capitals in another case", s.pv.Pager().Matches())
	}
}
