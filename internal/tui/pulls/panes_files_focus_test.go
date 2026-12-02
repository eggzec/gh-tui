package pulls

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/eggzec/gh-tui/pkg/bubbles/panes"
)

// sgrOf returns the escape that opens the style of s, so that a test can tell
// the corners drawn with one style from those drawn with another.
func sgrOf(s lipgloss.Style) string {
	out := s.Render("x")
	open, _, _ := strings.Cut(out, "x")
	return open
}

// TestFilesSplitMarksOneBox checks that the Files split draws exactly one box
// in the focus color: the tree while it has the focus, the diff after Tab.
func TestFilesSplitMarksOneBox(t *testing.T) {
	t.Parallel()
	h, m, _ := zoomedFiles(t, patched(), nil)
	hoverFile(t, h, m)
	focus := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0001"))
	plain := lipgloss.NewStyle().Foreground(lipgloss.Color("#0001ff"))
	m.frames.EdgeFocus, m.frames.Edge = focus, plain
	fo, pl := sgrOf(focus)+"╭", sgrOf(plain)+"╭"

	tests := []struct {
		name string
		sub  panes.Role
	}{
		{"the tree has the focus", panes.List},
		{"the diff has the focus", panes.Preview},
	}
	for _, tt := range tests {
		if (tt.sub == panes.Preview) != (m.ctl.Nav.Sub(paneFiles) == panes.Preview) {
			press(t, h, "tab")
		}
		l := m.layout()
		out := m.panes(l)
		if got := strings.Count(out, fo); got != 1 {
			t.Errorf("%s: %d boxes in the focus color, want 1", tt.name, got)
		}
		if got := strings.Count(out, pl); got != 1 {
			t.Errorf("%s: %d boxes in the border color, want 1", tt.name, got)
		}
		for _, b := range l.Boxes {
			want := b.Role == tt.sub
			if got := m.ctl.Nav.BoxFocus(l, b); got != want {
				t.Errorf("%s: box %v role %v focus = %v, want %v", tt.name, b.Pane, b.Role, got, want)
			}
		}
	}
}
