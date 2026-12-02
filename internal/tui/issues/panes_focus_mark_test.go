package issues

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// TestSplitMarksOneBox checks that the issue split draws exactly one box in
// the focus color, the list first and the preview after the step.
func TestSplitMarksOneBox(t *testing.T) {
	t.Parallel()
	_, m := longPreview(t)
	focus := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0001"))
	plain := lipgloss.NewStyle().Foreground(lipgloss.Color("#0001ff"))
	m.frames.EdgeFocus, m.frames.Edge = focus, plain
	sgr := func(s lipgloss.Style) string {
		out := s.Render("x")
		open, _, _ := strings.Cut(out, "x")
		return open + "╭"
	}
	fo, pl := sgr(focus), sgr(plain)
	for i, name := range []string{"the list has the focus", "the preview has the focus"} {
		if i == 1 {
			m.ctl.Nav.Step(m.paneLayout(), 1)
		}
		out := m.drawPanes(m.paneLayout())
		if got := strings.Count(out, fo); got != 1 {
			t.Errorf("%s: %d boxes in the focus color, want 1", name, got)
		}
		if got := strings.Count(out, pl); got != 1 {
			t.Errorf("%s: %d boxes in the border color, want 1", name, got)
		}
	}
}
