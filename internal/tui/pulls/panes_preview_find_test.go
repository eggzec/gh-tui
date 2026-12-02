package pulls

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// longPreview opens the Development pane zoomed on an issue whose preview is
// longer than the screen, with the focus on the preview.
func longPreview(t *testing.T) (*host, *panesModal) {
	t.Helper()
	h := openedDev(t, &fakeDev{links: devLinks(), body: 80})
	m := h.modal()
	press(t, h, "z")
	press(t, h, "down")
	m.View()
	press(t, h, "tab")
	m.View()
	return h, m
}

func TestPreviewFindJumpsToMatch(t *testing.T) {
	t.Parallel()
	h, m := longPreview(t)
	for _, k := range []string{"/", "3", "9", "enter"} {
		press(t, h, k)
	}
	if m.pv.pager.Capturing() {
		t.Error("the find still has the keys after enter")
	}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "Early 39.") {
		t.Errorf("the match isn't in view:\n%s", v)
	}
}

func TestPreviewQuickFilterKeepsMatches(t *testing.T) {
	t.Parallel()
	h, m := longPreview(t)
	for _, k := range []string{"&", "3", "9", "enter"} {
		press(t, h, k)
	}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "Early 39.") || strings.Contains(v, "Early 1.") {
		t.Errorf("the filter shows the wrong lines:\n%s", v)
	}
}

func TestPreviewScrollFromTheList(t *testing.T) {
	t.Parallel()
	h := openedDev(t, &fakeDev{links: devLinks(), body: 80})
	m := h.modal()
	press(t, h, "z")
	press(t, h, "down")
	m.View()
	press(t, h, "J")
	m.View()
	if previewTop(m) == 0 {
		t.Error("J from the list didn't scroll the preview")
	}
}
