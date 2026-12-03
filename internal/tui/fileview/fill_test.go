package fileview

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

func TestMarkdown(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"README.md":          true,
		"docs/Guide.MD":      true,
		"notes.markdown":     true,
		"README":             true,
		"sub/readme":         true,
		"README.txt":         false,
		"READMEFIRST":        false,
		"main.go":            false,
		"markdown":           false,
		"docs/md":            false,
		"CHANGELOG.mdx":      false,
		".md":                true,
		"archive.md.tar.gz":  false,
		"dir.md/inside.json": false,
	} {
		if got := Markdown(name); got != want {
			t.Errorf("Markdown(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestFill(t *testing.T) {
	t.Parallel()
	blob := func(path string) core.TreeEntry {
		return core.TreeEntry{Path: path, Type: core.EntryBlob, Mode: "100644"}
	}
	link := core.TreeEntry{Path: "ln", Type: core.EntryBlob, Mode: core.ModeSymlink}
	for name, c := range map[string]struct {
		e        core.TreeEntry
		b        core.Blob
		err      error
		md       bool
		want     string
		wantOK   bool
		wantRend bool
	}{
		"too large":          {e: blob("big.bin"), err: &core.TooLargeError{Size: 5 << 20, Limit: 1 << 20}, want: "files.preview.max_size"},
		"error":              {e: blob("a.go"), err: errors.New("boom"), want: "boom"},
		"binary":             {e: blob("a.png"), b: core.Blob{Binary: true}, want: "Binary file, not shown"},
		"symlink":            {e: link, b: core.Blob{Content: []byte("target.go")}, want: "Symbolic link " + "-> target.go"},
		"markdown":           {e: blob("README.md"), b: core.Blob{Content: []byte("# Hi")}, md: true, wantOK: true, wantRend: true},
		"markdown as source": {e: blob("README.md"), b: core.Blob{Content: []byte("# Hi")}, want: "# Hi", wantOK: true},
		"plain":              {e: blob("a.go"), b: core.Blob{Content: []byte("package a\n")}, want: "package a", wantOK: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pg := pager.New()
			pg.SetSize(80, 10)
			var rendered bool
			var md func(path, src string) pager.Render
			if c.md {
				md = func(_, _ string) pager.Render {
					rendered = true
					return func(int) string { return "rendered" }
				}
			}
			_, ok := Fill(&pg, c.e, c.b, c.err, ui.Icons{Arrow: "->"}, md)
			if ok != c.wantOK {
				t.Errorf("ok = %v, want %v", ok, c.wantOK)
			}
			if rendered != c.wantRend {
				t.Errorf("rendered = %v, want %v", rendered, c.wantRend)
			}
			if got := ansi.Strip(pg.View()); !strings.Contains(got, c.want) {
				t.Errorf("the pager lacks %q:\n%s", c.want, got)
			}
		})
	}
}
