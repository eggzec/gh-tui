package issues

import (
	"context"
	"testing"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
)

// blockersTop is how far the preview of the hovered Blockers row is scrolled.
func blockersTop(m *detailModal) int {
	return previewTop(m)
}

// openedTwoBlockers is openedBlockers for an issue with two blockers, so the
// list has a second row to move to.
func openedTwoBlockers(t *testing.T, f *fakePreviews) (*host, *detailModal) {
	t.Helper()
	svc := newFakeService(sampleIssues(12))
	svc.deps = func(_ context.Context, _ core.RepoRef, n int, kind string) ([]core.Dependency, error) {
		if n == 999 && kind == depBlockedBy {
			return []core.Dependency{
				{Number: 12, Title: "Fix the thing", State: core.StateOpen},
				{Number: 13, Title: "Fix another", State: core.StateOpen},
			}, nil
		}
		if n == 999 {
			return nil, core.ErrNotFound
		}
		return nil, nil
	}
	h := started(t, svc, 120, 30, WithPreviews(f))
	press(t, h, "down", "enter")
	m := h.modal()
	if m == nil {
		t.Fatal("enter didn't open the issue")
	}
	press(t, h, "*", "5")
	if !m.ctl.Zoom.Zoomed() {
		press(t, h, "z")
	}
	m.View()
	press(t, h, "l", "down")
	return h, m
}

// TestSplitKeyRule holds the rule of a zoomed pane that has a preview: j and k
// move the side that has the focus, J and K the other side.
func TestSplitKeyRule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		preview   bool
		key       string
		wantMoved bool // the list moved to another row
		wantTop   bool // the preview scrolled
	}{
		{"list j moves rows", false, "j", true, false},
		{"list J scrolls the preview", false, "J", false, true},
		{"preview j scrolls", true, "j", false, true},
		{"preview J moves rows", true, "J", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, m := openedTwoBlockers(t, &fakePreviews{body: 80})
			m.View()
			if tc.preview {
				press(t, h, "tab")
				m.View()
			}
			if got := m.ctl.Nav.InPreview(m.paneLayout()); got != tc.preview {
				t.Fatalf("in preview = %v, want %v", got, tc.preview)
			}
			id := m.slots.Hover(paneBlockers).ID
			for range 2 {
				press(t, h, tc.key)
				m.View()
			}
			if moved := m.slots.Hover(paneBlockers).ID != id; moved != tc.wantMoved {
				t.Errorf("rows moved = %v, want %v", moved, tc.wantMoved)
			}
			if !tc.wantMoved && (blockersTop(m) > 0) != tc.wantTop {
				t.Errorf("preview offset = %d, scrolled want %v", blockersTop(m), tc.wantTop)
			}
			if got := m.ctl.Nav.InPreview(m.paneLayout()); got != tc.preview {
				t.Error("the focus moved to the other side")
			}
		})
	}
}

func TestZoomUnzoomsFromEitherSide(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"z", "backspace"} {
		for _, preview := range []bool{false, true} {
			h, m := openedTwoBlockers(t, &fakePreviews{body: 80})
			m.View()
			if preview {
				press(t, h, "tab")
				m.View()
			}
			if key == "z" {
				press(t, h, key)
			} else if _, ok := m.Act(ui.ActBack); !ok {
				t.Error("back was not taken by the zoomed modal")
			}
			if m.ctl.Zoom.User() {
				t.Errorf("%s with the focus in the preview = %v left the pane zoomed", key, preview)
			}
		}
	}
}

// previewTop is how far the pager of the preview is scrolled.
func previewTop(m *detailModal) int { return m.side.pager.Position().Top }
