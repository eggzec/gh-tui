package issues

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPreviewFindJumpsToMatch(t *testing.T) {
	t.Parallel()
	h, m := longPreview(t)
	press(t, h, "tab")
	if previewTop(m) != 0 {
		t.Fatalf("the preview starts at %d", previewTop(m))
	}
	press(t, h, "/", "3", "9", "enter")
	if m.side.pager.Pager().Capturing() {
		t.Error("the find still has the keys after enter")
	}
	if previewTop(m) == 0 {
		t.Error("the find left the preview at the top")
	}
	if !strings.Contains(ansi.Strip(m.View()), "Early 39.") {
		t.Errorf("the match isn't in view:\n%s", ansi.Strip(m.View()))
	}
}

func TestPreviewQuickFilterKeepsMatches(t *testing.T) {
	t.Parallel()
	h, m := longPreview(t)
	press(t, h, "tab")
	press(t, h, "&", "3", "9", "enter")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "Early 39.") || strings.Contains(v, "Early 1.") {
		t.Errorf("the filter shows the wrong lines:\n%s", v)
	}
}

func TestSplitScrollKeysFollowTheFocus(t *testing.T) {
	t.Parallel()
	h, m := longPreview(t)
	list := m.side.inv.View()
	press(t, h, "J")
	if previewTop(m) == 0 {
		t.Error("J from the list didn't scroll the preview")
	}
	if m.side.inv.View() != list {
		t.Error("J from the list moved the list")
	}
	press(t, h, "tab")
	top := previewTop(m)
	press(t, h, "j")
	if previewTop(m) != top+1 {
		t.Errorf("j in the preview moved it to %d, want %d", previewTop(m), top+1)
	}
	press(t, h, "J")
	if previewTop(m) != top+1 {
		t.Error("J in the preview scrolled the preview")
	}
}
