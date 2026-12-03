package fileview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

func newView(opts ...Option) *View {
	pg := pager.New(pager.WithKeyMap(pager.NewKeyMap(ui.In(config.Default().Keys, "preview"))))
	v := New(pg, opts...)
	v.SetSize(60, 12)
	return v
}

func numbered(n int) core.Blob {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return core.Blob{Content: []byte(b.String())}
}

func entry(path string) core.TreeEntry {
	return core.TreeEntry{Path: path, Type: core.EntryBlob, Mode: "100644"}
}

func TestViewShowKeepsTerms(t *testing.T) {
	t.Parallel()
	v := newView()
	v.SetHighlight("line 30", "line 40")
	v.Show(entry("a.txt"), numbered(60), nil)
	if v.Pager().Matches() != 2 {
		t.Fatalf("%d matches after the first Show, want 2", v.Pager().Matches())
	}
	if line, _ := v.Pager().Current(); line != 29 {
		t.Fatalf("at line %d, want the first match, 29", line)
	}
	v.Scroll(true)
	v.Show(entry("b.txt"), numbered(60), nil)
	if v.Pager().Matches() != 2 {
		t.Fatalf("%d matches after the second Show, want 2", v.Pager().Matches())
	}
	if line, _ := v.Pager().Current(); line != 29 {
		t.Errorf("at line %d after the second Show, want the first match, 29", line)
	}
}

func TestViewScrollUnfocused(t *testing.T) {
	t.Parallel()
	v := newView()
	v.Show(entry("a.txt"), numbered(60), nil)
	if v.Focused() {
		t.Fatal("the view starts focused")
	}
	top := func() string { return strings.TrimSpace(strings.SplitN(ansi.Strip(v.Draw()), "\n", 2)[0]) }
	if got := top(); !strings.HasSuffix(got, "line 1") {
		t.Fatalf("top row is %q, want line 1", got)
	}
	v.Scroll(true)
	if got := top(); !strings.HasSuffix(got, "line 2") {
		t.Errorf("Scroll down shows %q on top, want line 2", got)
	}
	v.Scroll(false)
	if got := top(); !strings.HasSuffix(got, "line 1") {
		t.Errorf("Scroll up shows %q on top, want line 1", got)
	}
	if v.Focused() {
		t.Error("Scroll left the view focused")
	}
}

func TestViewSetRaw(t *testing.T) {
	t.Parallel()
	rendered := 0
	v := newView(WithMarkdown(Rendering{Render: func(_, _ string) pager.Render {
		rendered++
		return func(int) string { return "RENDERED" }
	}}))
	md := core.Blob{Content: []byte("# Title\n")}
	v.Show(entry("README.md"), md, nil)
	if got := ansi.Strip(v.Draw()); !strings.Contains(got, "RENDERED") || rendered != 1 {
		t.Fatalf("rendered %d times:\n%s", rendered, got)
	}
	v.SetRaw(true)
	if !v.Raw() {
		t.Fatal("Raw is false after SetRaw(true)")
	}
	v.Show(entry("README.md"), md, nil)
	got := ansi.Strip(v.Draw())
	if strings.Contains(got, "RENDERED") || !strings.Contains(got, "# Title") || rendered != 1 {
		t.Errorf("raw markdown (rendered %d times) should show the source:\n%s", rendered, got)
	}
}

func TestViewSizeFollowsMarkdown(t *testing.T) {
	t.Parallel()
	rows := -1
	v := newView(WithMarkdown(Rendering{Height: func(n int) { rows = n }}))
	v.SetSize(40, 9)
	if rows != 8 {
		t.Errorf("markdown told %d rows, want 8", rows)
	}
}
