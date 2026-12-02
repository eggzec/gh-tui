package pulls

import (
	"testing"

	"github.com/eggzec/gh-tui/internal/tui/prpanes/slots"
)

// previewTop is how far the preview of the hovered Development row is scrolled.
func previewTop(m *panesModal) int {
	return m.slots.Previews().Get(slots.Key{Pane: paneDevelopment, ID: m.slots.Hover(paneDevelopment).ID})
}

// TestSplitKeyRule holds the rule of a zoomed pane that has a preview: j and k
// move the side that has the focus, J and K the other side, and z unzooms from
// either.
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
			h := openedDev(t, &fakeDev{links: devLinks(), body: 80})
			m := h.modal()
			press(t, h, "z")
			press(t, h, "down")
			m.View()
			if tc.preview {
				press(t, h, "tab")
				m.View()
			}
			if got := m.ctl.Nav.InPreview(m.layout()); got != tc.preview {
				t.Fatalf("in preview = %v, want %v", got, tc.preview)
			}
			id := m.slots.Hover(paneDevelopment).ID
			// A first press may only draw the preview, so press twice.
			for range 2 {
				press(t, h, tc.key)
				m.View()
			}
			if moved := m.slots.Hover(paneDevelopment).ID != id; moved != tc.wantMoved {
				t.Errorf("rows moved = %v, want %v", moved, tc.wantMoved)
			}
			if !tc.wantMoved && (previewTop(m) > 0) != tc.wantTop {
				t.Errorf("preview offset = %d, scrolled want %v", previewTop(m), tc.wantTop)
			}
			if got := m.ctl.Nav.InPreview(m.layout()); got != tc.preview {
				t.Errorf("the focus moved to the other side")
			}
		})
	}
}

func TestZoomUnzoomsFromEitherSide(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"z", "backspace"} {
		for _, preview := range []bool{false, true} {
			h := openedDev(t, &fakeDev{links: devLinks(), body: 80})
			m := h.modal()
			press(t, h, "z")
			press(t, h, "down")
			m.View()
			if preview {
				press(t, h, "tab")
				m.View()
			}
			press(t, h, key)
			if m.ctl.Zoom.User() {
				t.Errorf("%s from the preview side %v left the pane zoomed", key, preview)
			}
		}
	}
}

func TestOtherKeysUnzoomedDoNothing(t *testing.T) {
	t.Parallel()
	h := openedDev(t, &fakeDev{links: devLinks(), body: 80})
	m := h.modal()
	press(t, h, "down")
	m.View()
	id := m.slots.Hover(paneDevelopment).ID
	press(t, h, "J")
	if got := m.slots.Previews().Get(slots.Key{Pane: paneDevelopment, ID: id}); got != 0 {
		t.Fatalf("J scrolled a preview that isn't shown: %d", got)
	}
	if m.slots.Hover(paneDevelopment).ID != id {
		t.Fatal("J moved the list while unzoomed")
	}
}
