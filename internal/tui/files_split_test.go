package tui

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
)

// zoomedFiles is the keys app with the files tree zoomed at the size, over
// a service whose blob read fails when blobErr is set.
func zoomedFiles(t *testing.T, w, h int, blobErr error) *Model {
	t.Helper()
	m := wiredApp(t, brokenFiles{blobErr: blobErr}, brokenIssues{}, brokenOwners{})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	tap(t, m, "z")
	tap(t, m, "j")
	return m
}

// The zoomed tree shows the file under the cursor in a passive preview
// beside it.
func TestFilesSplitZoomed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 120, 40, nil)
		if s := screenText(m); !strings.Contains(s, "README.md") || !strings.Contains(s, "Keys") {
			t.Errorf("no preview of the file beside the zoomed tree:\n%s", s)
		}
		if top := ansi.Strip(m.prev.top); !strings.Contains(top, "README.md") {
			t.Errorf("the box is titled %q, want the file", top)
		}
		golden.RequireEqual(t, m.View().Content)
	})
}

// With the focus on the preview, j and k scroll it, and the focus goes back
// to the tree with tab.
func TestFilesSplitPreviewScrolls(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 120, 40, nil)
		before := m.prev.preview.PreviewView()
		tap(t, m, "tab")
		if !m.previewFocused() {
			t.Fatal("tab did not focus the preview")
		}
		tap(t, m, "j")
		after := m.prev.preview.PreviewView()
		if after == before {
			t.Errorf("the preview did not scroll:\n%s", after)
		}
		tap(t, m, "tab")
		if m.previewFocused() {
			t.Fatal("tab did not focus the tree")
		}
		tap(t, m, "j")
		if m.prev.preview.PreviewView() != after {
			t.Error("the preview scrolled without the focus")
		}
	})
}

// J and K scroll the preview from the tree, which keeps the focus.
func TestFilesSplitScrollFromTree(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 120, 40, nil)
		before := m.prev.preview.PreviewView()
		tap(t, m, "J")
		down := m.prev.preview.PreviewView()
		if down == before || m.previewFocused() {
			t.Errorf("J did not scroll the preview from the tree:\n%s", down)
		}
		tap(t, m, "K")
		if m.prev.preview.PreviewView() != before {
			t.Error("K did not scroll the preview back")
		}
	})
}

// With the focus on the preview, / starts a find that takes every key.
func TestFilesSplitFindCaptures(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 120, 40, nil)
		tap(t, m, "tab")
		tap(t, m, "/")
		c, ok := m.focused().section.(ui.Capturer)
		if !ok || !c.Capturing() {
			t.Fatal("/ did not open a find in the preview")
		}
		tap(t, m, "q")
		tap(t, m, "tab")
		if !m.splitShown() || !m.previewFocused() || !c.Capturing() {
			t.Error("a typed key reached the app")
		}
	})
}

// A preview of a file has no editor: the press of the edit action, which
// the command line sends, does nothing over it, whether or not a key is bound.
func TestFilesPreviewHasNoEdit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := wiredApp(t, brokenFiles{}, brokenIssues{}, brokenOwners{})
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		tap(t, m, "j")
		tap(t, m, "enter")
		if s := screenText(m); !strings.Contains(s, "Keys") {
			t.Fatalf("the file did not open:\n%s", s)
		}
		msg := keymap.ActionPress("preview.edit")
		if cmd := m.key(msg); cmd != nil {
			t.Errorf("the edit action ran a command over a file: %T", cmd())
		}
		if s := screenText(m); strings.Contains(s, "No editor") {
			t.Errorf("the edit action reached the pager:\n%s", s)
		}
	})
}

// A file that is not cached shows a placeholder, and no read.
func TestFilesSplitMiss(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 120, 40, errors.New("boom"))
		if s := screenText(m); !strings.Contains(s, "Not read yet.") || strings.Contains(s, "boom") {
			t.Errorf("want the placeholder, without a read:\n%s", s)
		}
		golden.RequireEqual(t, m.View().Content)
	})
}

// A narrow screen zooms the tree alone.
func TestFilesSplitNarrow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := zoomedFiles(t, 80, 24, nil)
		if s := screenText(m); strings.Contains(s, "Keys") {
			t.Errorf("a narrow screen has a preview box:\n%s", s)
		}
		// There is no preview to flip to.
		tap(t, m, "tab")
		if m.previewFocused() || m.splitShown() {
			t.Error("tab flipped to a preview that is not shown")
		}
		if s := screenText(m); strings.Contains(s, "Keys") {
			t.Errorf("tab showed a preview on a narrow screen:\n%s", s)
		}
		golden.RequireEqual(t, m.View().Content)
	})
}
