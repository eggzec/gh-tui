package files

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
	"github.com/eggzec/gh-tui/pkg/bubbles/toast"
)

// Rows of the top-level files of the sample.
const (
	rowGitignore = 3
	rowAgents    = 4
	rowLink      = 5
	rowGoMod     = 6
	rowReadme    = 7
)

// openRow returns a host whose section has row i of gh-tui selected and
// enter pressed on it.
func openRow(t *testing.T, f *fake, i int) *host {
	t.Helper()
	h := newHost(loaded(t, f, 40, 12))
	h.keys(slices.Repeat([]string{"down"}, i)...)
	h.keys("enter")
	return h
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name  string
		row   int
		title string
		want  string
	}{
		{"text", rowAgents, "AGENTS.md", "Guidance for anyone."},
		{"too large", rowReadme, "README with spaces.md", "README with spaces.md is 2.9 KiB, over the 1000 B limit"},
		{"binary", rowGoMod, "go.mod", "Binary file, not shown"},
		{"symlink", rowLink, "CLAUDE.md", "Symbolic link → AGENTS.md"},
		{"error", rowGitignore, ".gitignore", errMark + " Something went wrong"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := sampleFake()
			h := openRow(t, f, tt.row)
			m := h.top()
			if m == nil {
				t.Fatal("enter opened no modal")
			}
			if got := m.Title(); got != tt.title {
				t.Errorf("title = %q, want %q", got, tt.title)
			}
			if got := h.modal(); !strings.Contains(got, tt.want) {
				t.Errorf("preview = %q, want %q in it", got, tt.want)
			}
			if len(f.blobReads) != 1 || f.blobReads[0].Size != sampleSize(tt.row) {
				t.Errorf("blob reads = %+v, want one with the size from the tree", f.blobReads)
			}
		})
	}
}

// A message in the preview, such as a link's arrow, is drawn again when the icons change, and the text
// of a file isn't.
func TestPreviewSettingsIcons(t *testing.T) {
	ascii := ui.NewIcons(config.IconsASCII)
	c, err := config.Default().Set("ui.icons", config.IconsASCII)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		row  int
		want string
	}{
		{"symlink", rowLink, "Symbolic link " + ascii.Arrow + " AGENTS.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := openRow(t, sampleFake(), tt.row)
			if got := h.modal(); strings.Contains(got, tt.want) {
				t.Fatalf("preview = %q, already has %q", got, tt.want)
			}
			h.run(func() tea.Msg { return ui.SettingsMsg{Config: c} })
			if got := h.modal(); !strings.Contains(got, tt.want) {
				t.Errorf("preview = %q, want %q in it", got, tt.want)
			}
		})
	}
	t.Run("reloading keeps the spinner", func(t *testing.T) {
		t.Parallel()
		f := sampleFake()
		sha := f.trees[treeKey(ghTUI, "")].Entries[rowGoMod].SHA
		f.blobErrs = map[string]error{sha: core.ErrOffline}
		h := openRow(t, f, rowGoMod)
		p := h.top().(*preview)
		if p.failed == nil {
			t.Fatal("the load did not fail")
		}
		// The read again, whose fetch is not run, so the load is pending.
		_ = p.Update(ui.OnlineMsg{})
		before := ansi.Strip(p.View())
		_ = p.Update(ui.SettingsMsg{Config: c})
		if p.failed != nil {
			t.Error("the pending load shows the failure")
		}
		if got := ansi.Strip(p.View()); got != before {
			t.Errorf("preview = %q, want it as it was while loading: %q", got, before)
		}
	})
	t.Run("text keeps its place", func(t *testing.T) {
		t.Parallel()
		h := openRow(t, sampleFake(), rowAgents)
		p := h.top().(*preview)
		if !p.text() {
			t.Fatal("the text of a file is a message")
		}
		h.run(func() tea.Msg { return ui.SettingsMsg{Config: c} })
		if !p.text() {
			t.Error("the text of a file became a message")
		}
	})
}

// sampleSize returns the size of row i in the sample tree.
func sampleSize(i int) int64 {
	return sampleFake().trees[treeKey(ghTUI, "")].Entries[i].Size
}

// Right and l preview a file, as enter does, where on a folder they expand.
func TestPreviewByExpandKey(t *testing.T) {
	for _, k := range []string{"l", "right"} {
		t.Run(k, func(t *testing.T) {
			h := newHost(loaded(t, sampleFake(), 40, 12))
			h.keys(slices.Repeat([]string{"down"}, rowAgents)...)
			h.keys(k)
			m := h.top()
			if m == nil || m.Title() != "AGENTS.md" {
				t.Fatalf("%s on a file opened %v, want the preview of AGENTS.md", k, m)
			}
		})
	}
}

func TestPreviewNested(t *testing.T) {
	f := sampleFake()
	h := newHost(loaded(t, f, 40, 12))
	h.keys("l", "down", "l", "down", "enter")
	if got := h.top().Title(); got != "cmd/gh-tui/main.go" {
		t.Errorf("title = %q, want the path from the root", got)
	}
	if got := h.modal(); !strings.Contains(got, `fmt.Println("hello")`) {
		t.Errorf("preview = %q, want main.go", got)
	}
}

func TestPreviewFromCache(t *testing.T) {
	f := sampleFake()
	h := openRow(t, f, rowAgents)
	h.keys("q")
	h.keys("enter")
	if n := len(f.blobReads); n != 1 {
		t.Errorf("%d blob reads, want the second preview from the cache", n)
	}
	if got := h.modal(); !strings.Contains(got, "Guidance for anyone.") {
		t.Errorf("preview = %q, want the cached content", got)
	}
}

// Enter on a directory does nothing: its SHA names a tree, which the blob API
// does not serve.
func TestPreviewDirectory(t *testing.T) {
	for _, row := range []int{0, 1} {
		f := sampleFake()
		h := openRow(t, f, row)
		if h.top() != nil || len(f.blobReads) != 0 {
			t.Errorf("row %d: a directory opened %v and read %v, want neither", row, h.top(), f.blobReads)
		}
		if len(h.got) != 0 {
			t.Errorf("row %d: messages = %#v, want none", row, h.got)
		}
	}
}

func TestPreviewSubmodule(t *testing.T) {
	f := sampleFake()
	h := openRow(t, f, 2)
	if h.top() != nil || len(f.blobReads) != 0 {
		t.Errorf("a submodule opened %v and read %v, want neither", h.top(), f.blobReads)
	}
	want := ui.NotifyMsg{Level: toast.Info,
		Text: "vendor-lib is a submodule, with its files in another repository."}
	if !slices.Equal(h.got, []tea.Msg{want}) {
		t.Errorf("messages = %#v, want %#v", h.got, want)
	}
}

func TestPreviewSearchTypesO(t *testing.T) {
	h := openRow(t, sampleFake(), rowAgents)
	h.got = nil
	h.keys("/", "o")
	if len(h.got) != 0 || !strings.Contains(h.modal(), "/o") {
		t.Errorf("o in the search sent %#v, preview %q", h.got, h.modal())
	}
}

func TestPreviewClose(t *testing.T) {
	h := openRow(t, sampleFake(), rowAgents)
	p, _ := h.top().(*preview)
	h.keys("q")
	if h.top() != nil {
		t.Fatal("q didn't close the preview")
	}
	if !slices.Contains(h.got, tea.Msg(ui.CloseModalMsg{Modal: p})) {
		t.Errorf("messages = %#v, want the preview closed", h.got)
	}
	if p.ctx.Err() == nil {
		t.Error("closing didn't cancel the preview's loads")
	}
}

func TestPreviewIgnoresOtherResults(t *testing.T) {
	f := sampleFake()
	e := f.trees[treeKey(ghTUI, "")].Entries[rowAgents]
	p := newPreview(t.Context(), f, "", ghTUI, "", e, config.Default().Keys, ui.Voice{}, "", ui.NewIcons(""), nil, false)
	p.SetSize(40, 4)
	_ = p.load()
	other := newPreview(t.Context(), f, "", ghTUI, "", e, config.Default().Keys, ui.Voice{}, "", ui.NewIcons(""), nil, false)
	_ = p.Update(blobMsg{id: other.pager.ID(), err: errNoTree})
	if cmd := p.Update(pager.CloseMsg{ID: other.pager.ID()}); cmd != nil {
		t.Error("the close of another pager closed the preview")
	}
	if got := p.View(); !strings.Contains(got, "Loading") {
		t.Errorf("preview = %q, want it still loading", got)
	}
}

func TestPreviewHelp(t *testing.T) {
	h := openRow(t, sampleFake(), rowAgents)
	has := func(bs []key.Binding, k string) bool {
		return slices.ContainsFunc(bs, func(b key.Binding) bool { return b.Help().Key == k })
	}
	short := func() []key.Binding { return ui.Hints{Layers: h.top().KeyLayers()}.ShortHelp() }
	if short := short(); has(short, "o") || !has(short, "q/esc") {
		t.Errorf("help lists %v, want the pager keys and no o", short)
	}
}

func TestPreviewFileOfAnotherSection(t *testing.T) {
	// The file is found by a search, before any repository is selected.
	h := newHost(newSection(t, sampleFake(), 40, 12))
	h.run(func() tea.Msg { return ui.OpenFileMsg{Repo: ghTUI, Path: "AGENTS.md", SHA: file("AGENTS.md", 0).SHA} })
	m := h.top()
	if m == nil || m.Title() != "AGENTS.md" {
		t.Fatalf("OpenFileMsg opened %v, want the preview of AGENTS.md", m)
	}
	if got := h.modal(); !strings.Contains(got, "Guidance for anyone.") {
		t.Errorf("preview = %q, want the file", got)
	}
}

func TestPreviewFileFinds(t *testing.T) {
	for _, cached := range []bool{true, false} {
		fake := sampleFake()
		s := newSection(t, fake, 40, 12)
		h := newHost(s)
		sha := file("AGENTS.md", 0).SHA
		fake.cachedBlobs[sha] = cached
		h.run(func() tea.Msg {
			return ui.OpenFileMsg{Repo: ghTUI, Path: "AGENTS.md", SHA: sha, Terms: []string{"anyone"}}
		})
		p, ok := h.top().(*preview)
		if !ok {
			t.Fatalf("cached %v: OpenFileMsg opened %v, want a preview", cached, h.top())
		}
		if p.pager.Query() != "anyone" || p.pager.Matches() != 1 {
			t.Errorf("cached %v: search %q with %d matches, want 1 of %q", cached, p.pager.Query(), p.pager.Matches(), "anyone")
		}
		if s.tree != nil {
			t.Errorf("cached %v: the preview of a found file changed the tree to %v", cached, s.repo)
		}
	}
}

// Each term is marked as it is, with smart case on its own: a term without a
// capital ignores case, one with a capital is exact.
func TestPreviewFileMarksEachTerm(t *testing.T) {
	sha := file("AGENTS.md", 0).SHA
	for _, tt := range []struct {
		terms []string
		want  int
	}{
		{[]string{"guidance"}, 1},
		{[]string{"GUIDANCE"}, 0},
		{[]string{"guidance", "anyone"}, 2},
		{[]string{"GUIDANCE", "anyone"}, 1},
		{[]string{"guidance", "Anyone"}, 1},
	} {
		h := newHost(newSection(t, sampleFake(), 40, 12))
		h.run(func() tea.Msg { return ui.OpenFileMsg{Repo: ghTUI, Path: "AGENTS.md", SHA: sha, Terms: tt.terms} })
		p, ok := h.top().(*preview)
		if !ok {
			t.Fatalf("%v: OpenFileMsg opened %v, want a preview", tt.terms, h.top())
		}
		if got := p.pager.Matches(); got != tt.want {
			t.Errorf("%v: %d matches, want %d", tt.terms, got, tt.want)
		}
	}
}

// A file over the warning limit is asked about, so its preview words the
// limit as the question does and not as a view that doesn't ask.
func TestPreviewWarnLimitWords(t *testing.T) {
	const anyway = "Open it to load it anyway."
	f := sampleFake()
	readme := file("README with spaces.md", 3_000)
	f.blobErrs[readme.SHA] = &core.TooLargeError{Size: 3_000, Limit: 1_000, Warn: true}
	h := newHost(newSection(t, f, 80, 12))
	h.run(func() tea.Msg { return ui.OpenFileMsg{Repo: ghTUI, Path: readme.Path, SHA: readme.SHA} })
	if _, ok := h.top().(*ui.ConfirmModal); !ok {
		t.Fatalf("the warn limit opened %v, want the question", h.top())
	}
	p, ok := h.modals[0].(*preview)
	if !ok {
		t.Fatalf("under the question is %v, want the preview", h.modals[0])
	}
	if got := ansi.Strip(p.View()); !strings.Contains(got, "warning") || strings.Contains(got, anyway) {
		t.Errorf("the preview says %q, want the limit without %q", got, anyway)
	}
	h.run(func() tea.Msg { return ui.SettingsMsg{Config: config.Config{}} })
	if got := ansi.Strip(p.View()); strings.Contains(got, anyway) {
		t.Errorf("after a settings change the preview says %q", got)
	}
}

// Yes on the question reads the file again, and a settings change while it
// loads leaves the loading line alone.
func TestPreviewSettingsWhileReloading(t *testing.T) {
	f := sampleFake()
	readme := file("README with spaces.md", 3_000)
	f.blobErrs[readme.SHA] = &core.TooLargeError{Size: 3_000, Limit: 1_000, Warn: true}
	h := newHost(newSection(t, f, 80, 12))
	h.run(func() tea.Msg { return ui.OpenFileMsg{Repo: ghTUI, Path: readme.Path, SHA: readme.SHA} })
	p := h.modals[0].(*preview)
	h.top().Update(press("y"))
	if p.failed != nil {
		t.Fatalf("the reload keeps the error %v", p.failed)
	}
	h.run(func() tea.Msg { return ui.SettingsMsg{Config: config.Config{}} })
	if got := ansi.Strip(p.View()); strings.Contains(got, "warning") {
		t.Errorf("the preview says %q while it reloads", got)
	}
}

// The terms stay marked when the markdown goes rendered and raw again.
func TestPreviewTermsAcrossRaw(t *testing.T) {
	sha := file("AGENTS.md", 0).SHA
	h := newHost(newSection(t, sampleFake(), 40, 12))
	h.run(func() tea.Msg {
		return ui.OpenFileMsg{Repo: ghTUI, Path: "AGENTS.md", SHA: sha, Terms: []string{"guidance"}}
	})
	p := h.top().(*preview)
	if got := p.pager.Matches(); got != 1 {
		t.Fatalf("%d matches before the toggle, want 1", got)
	}
	for _, raw := range []bool{false, true} {
		h.run(p.SetRaw(raw))
		if got := p.pager.Matches(); got != 1 || p.pager.Query() != "guidance" {
			t.Errorf("raw=%v: %d matches of %q, want 1 of \"guidance\"", raw, got, p.pager.Query())
		}
	}
}

// The preview opens on the first line with a term, not at the top.
func TestPreviewOpensOnFirstMatch(t *testing.T) {
	var sb strings.Builder
	for i := range 60 {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	sb.WriteString("a Needle here\n")
	f := sampleFake()
	long := file("long.txt", 0)
	f.addBlob(long, sb.String())
	h := newHost(newSection(t, f, 40, 12))
	h.run(func() tea.Msg {
		return ui.OpenFileMsg{Repo: ghTUI, Path: long.Path, SHA: long.SHA, Terms: []string{"needle"}}
	})
	if got := h.modal(); !strings.Contains(got, "Needle") || strings.Contains(got, "line 0") {
		t.Errorf("the preview opens on:\n%s\nwant the line with Needle", got)
	}
}

func TestPreviewFileEscClosesAtOnce(t *testing.T) {
	sha := file("AGENTS.md", 0).SHA
	open := func() *host {
		h := newHost(newSection(t, sampleFake(), 40, 12))
		h.run(func() tea.Msg {
			return ui.OpenFileMsg{Repo: ghTUI, Path: "AGENTS.md", SHA: sha, Terms: []string{"anyone"}}
		})
		return h
	}
	h := open()
	h.keys("esc")
	if h.top() != nil {
		t.Error("esc should close a preview over the search it opened with")
	}
	// So does one of the user's own.
	h = open()
	h.keys("/", "G", "u", "i", "d", "enter", "esc")
	if h.top() != nil {
		t.Error("esc should close the preview at once over the user's search")
	}
}

func TestPreviewFileAtACommitOnALine(t *testing.T) {
	f := sampleFake()
	root := f.trees[treeKey(ghTUI, "")]
	f.addTree(ghTUI, "c0ffee", root.Entries...)
	h := newHost(newSection(t, f, 40, 12))
	h.height = 4
	h.run(func() tea.Msg {
		return ui.OpenFileMsg{Repo: ghTUI, Path: "cmd/gh-tui/main.go", Ref: "c0ffee", Line: 6}
	})
	p, ok := h.top().(*preview)
	if !ok {
		t.Fatalf("OpenFileMsg opened %v, want a preview", h.top())
	}
	if got := h.modal(); !strings.Contains(got, `fmt.Println("hello")`) || strings.Contains(got, "package main") {
		t.Errorf("preview = %q, want it on line 6", got)
	}
	refs := make([]string, 0, len(f.reads))
	for _, q := range f.reads {
		refs = append(refs, q.Ref)
	}
	if !slices.Equal(refs, []string{"c0ffee", cmdSHA, ghTUISHA}) {
		t.Errorf("read trees %v, want the commit and each directory on the way", refs)
	}
	h.got = nil
	h.keys("esc")
	if len(h.got) == 0 || h.got[0] != (ui.CloseModalMsg{Modal: p}) || p.ctx.Err() == nil {
		t.Errorf("esc sent %v, want the preview closed, and its reads ended", h.got)
	}
}

func TestPreviewFileAtACommitNotThere(t *testing.T) {
	f := sampleFake()
	f.addTree(ghTUI, "c0ffee", f.trees[treeKey(ghTUI, "")].Entries...)
	for _, name := range []string{"nope.go", "cmd/gh-tui", "go.mod/x"} {
		h := newHost(newSection(t, f, 40, 12))
		h.run(func() tea.Msg { return ui.OpenFileMsg{Repo: ghTUI, Path: name, Ref: "c0ffee"} })
		if got := strings.Join(strings.Fields(h.modal()), " "); !strings.Contains(got, errMark+" No such file at this commit.") {
			t.Errorf("%s: preview = %q, want why it isn't shown", name, got)
		}
	}
}

// TestPreviewKeysFollowTheConfig checks that the preview pages with the
// keys of its context: a rebound key pages, and the one it replaced
// doesn't.
func TestPreviewKeysFollowTheConfig(t *testing.T) {
	keys := config.Default().Keys
	keys.Set("preview.page_down", []string{"x"})
	e := sampleFake().trees[treeKey(ghTUI, "")].Entries[rowAgents]
	p := newPreview(t.Context(), sampleFake(), "", ghTUI, "", e, keys, ui.Voice{}, "", ui.NewIcons(""), nil, false)
	p.SetSize(40, 6)
	_ = p.pager.SetContent("long.txt", strings.Repeat("line\n", 100))
	status := func() string {
		for l := range strings.SplitSeq(ansi.Strip(p.View()), "\n") {
			if _, rest, ok := strings.Cut(l, "line "); ok && strings.Contains(rest, "/") {
				return strings.Fields(rest)[0]
			}
		}
		return ""
	}
	if got := status(); got != "1/100" {
		t.Fatalf("status = %q, want the top", got)
	}
	_ = p.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if got := status(); got != "1/100" {
		t.Errorf("space moved to %s, though page down is x", got)
	}
	_ = p.Update(press("x"))
	if got := status(); got == "1/100" {
		t.Error("x didn't page down")
	}
}
