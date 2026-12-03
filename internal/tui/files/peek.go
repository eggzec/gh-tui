package files

import (
	"path"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	filesvc "github.com/eggzec/gh-tui/internal/service/files"
	"github.com/eggzec/gh-tui/internal/tui/fileview"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

// peek is the passive preview beside the zoomed tree: it shows the file
// under the cursor from what the service has cached, and a one-line
// placeholder for what it hasn't. It reads nothing and asks for nothing, so
// moving the cursor sends no request; the reads ahead fill the cache, and
// the peek draws again when they report.
type peek struct {
	view *fileview.View
	// img draws the cached image of the file shown, and md renders its
	// markdown.
	img  *fileImage
	md   markdownView
	w, h int
	// at is what the box shows, so that a message that changes nothing of
	// it draws nothing again.
	at peekAt
	// cmd is the highlight that the last fill started, until PreviewCmd
	// hands it on. A newer fill makes an older result stale, and the pager
	// drops it.
	cmd tea.Cmd
}

// peekAt names what the peek last drew.
type peekAt struct {
	valid bool
	path  string
	sha   string
	state string
	w, h  int
}

// newPeek returns the peek of s.
func (s *Section) newPeek() *peek {
	p := &peek{}
	pg := pager.New(pager.WithKeyMap(pager.NewKeyMap(ui.In(s.rawKeys, "preview"))),
		pager.WithRenderedNotes(renderedNumbersNote, renderedChopNote))
	// The peek scrolls and finds like the preview of a file; the keys that
	// leave a pager stay with the app.
	km := pg.KeyMap()
	for _, b := range []*key.Binding{&km.Edit, &km.Quit, &km.Dismiss} {
		b.SetEnabled(false)
	}
	pg.SetKeyMap(km)
	// Only the images already on the terminal, and no files looked up in the
	// markdown: the text only.
	p.img = &fileImage{images: s.images, shown: shownText, ellipsis: s.icons.Ellipsis, cached: true}
	p.view = fileview.New(pg, fileview.WithImage(p.img),
		fileview.WithMarkdown(fileview.Rendering{Render: p.md.render}),
		fileview.WithIcons(func() ui.Icons { return s.icons }))
	p.view.SetRaw(s.rawMarkdown)
	return p
}

// setRaw sets whether markdown files show as their source, in the previews
// to come and the peek and finder that exist.
func (s *Section) setRaw(raw bool) {
	s.rawMarkdown = raw
	if s.peek != nil {
		s.peek.view.SetRaw(raw)
	}
	if s.finder != nil {
		s.finder.view.SetRaw(raw)
	}
}

// SetPreviewSize implements ui.Splitter.
func (s *Section) SetPreviewSize(width, height int) {
	p := s.peek
	p.w, p.h = max(width, 0), max(height, 0)
	p.view.SetSize(p.w, p.h)
	s.syncPeek(syncMoved)
}

// PreviewTitle implements ui.Splitter.
func (s *Section) PreviewTitle() string {
	if s.tree != nil {
		if e := s.selected(); e.Path != "" {
			return e.Path
		}
	}
	return "Preview"
}

// PreviewCmd implements ui.Splitter. It hands on the highlight of the file
// the peek shows, once.
func (s *Section) PreviewCmd() tea.Cmd {
	p := s.peek
	if p == nil {
		return nil
	}
	cmd := p.cmd
	p.cmd = nil
	return cmd
}

// SetPreviewFocus implements ui.Splitter. The pager reacts to keys only while
// the peek has the focus.
func (s *Section) SetPreviewFocus(focused bool) {
	p := s.peek
	if p == nil {
		return
	}
	s.peekFocus = focused
	if focused {
		p.view.Focus()
	} else {
		p.view.Blur()
	}
}

// peekShown reports whether the peek has room on screen.
func (s *Section) peekShown() bool {
	return s.peek != nil && s.peek.w > 0 && s.peek.h > 0
}

// Capturing implements ui.Capturer: the peek's prompt, a find or a filter
// typed, takes every key.
func (s *Section) Capturing() bool {
	return s.peekFocus && s.peekShown() && s.peek.view.Capturing()
}

// PreviewKey implements ui.Splitter. The pager scrolls and finds in the peek
// with its keys.
func (s *Section) PreviewKey(msg tea.KeyPressMsg) tea.Cmd {
	p := s.peek
	if p == nil || p.w == 0 || p.h == 0 {
		return nil
	}
	return p.view.Press(msg)
}

// updatePeek lets the peek's pager take the message of its highlight. Keys
// and the mouse are not for it: the peek is passive.
func (s *Section) updatePeek(msg tea.Msg) {
	p := s.peek
	if p == nil || p.w == 0 || p.h == 0 {
		return
	}
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		return
	}
	_ = p.view.Update(msg)
}

// PreviewView implements ui.Splitter.
func (s *Section) PreviewView() string {
	p := s.peek
	if p.w == 0 || p.h == 0 {
		return ""
	}
	return p.view.Draw()
}

// setPeekTheme styles the peek in t.
func (s *Section) setPeekTheme(t ui.Theme) {
	p := s.peek
	p.img.ellipsis = s.icons.Ellipsis
	p.view.SetStyles(t.Pager(s.icons))
	p.md.setTheme(t, s.icons)
	p.view.Pager().Rerender()
	s.syncPeek(syncLook)
}

// peekSync says why the peek is synced.
type peekSync int

const (
	// syncMoved: nothing but the cursor or the size may have changed.
	syncMoved peekSync = iota
	// syncCache: the cache may have changed. A cached text file that is
	// shown stays as it is, so its colours do not flash off.
	syncCache
	// syncLook: the theme or the settings changed, so all is drawn again.
	syncLook
)

// syncPeek shows the file under the cursor in the peek, from the cache
// only. It does nothing unless what is shown changed, or why says the
// cache or the look did.
func (s *Section) syncPeek(why peekSync) {
	p := s.peek
	if p == nil || p.w == 0 || p.h == 0 {
		return
	}
	var e core.TreeEntry
	if s.tree != nil {
		e = s.selected()
	}
	b, hit, state := s.peekState(e)
	at := peekAt{valid: true, path: e.Path, sha: e.SHA, state: state, w: p.w, h: p.h}
	if p.at == at && (why == syncMoved || why == syncCache && state == "hit") {
		return
	}
	p.at = at
	switch {
	case e.Path == "":
		p.view.Clear("", s.emptyPeek())
	case e.Dir():
		p.view.Clear(e.Path, s.dirText(e))
	case e.Submodule():
		p.view.Clear(e.Path, e.Path+" is a submodule, with its files in another repository.")
	case state == "binary":
		p.view.Clear(e.Path, "Binary file, not shown")
	case state == "image":
		// The cache names an image by its repository, so the peek asks
		// with the one shown now.
		p.img.repo = s.repo
		// An image the terminal does not show yet is a binary file.
		_ = p.view.Show(e, core.Blob{Size: e.Size, Binary: true}, nil)
	case hit:
		// The highlight Show returns is CPU only, no I/O: the peek queues it
		// for the app to run, and draws the text plain until it lands.
		p.cmd = p.view.Show(e, b, nil)
	case e.Size > s.prefetch.cursorMax && !e.Symlink():
		p.view.Clear(e.Path, ui.TooLargeText(e.Path, core.ErrTooLarge))
	default:
		p.view.Clear(e.Path, s.notRead())
	}
}

// peekState classifies e: whether the service has its content, and a name
// for what the peek will show.
func (s *Section) peekState(e core.TreeEntry) (b core.Blob, hit bool, state string) {
	switch {
	case e.Path == "":
		return b, false, "none"
	case e.Dir() || e.Submodule():
		return b, false, "tree"
	case binaryExt[strings.ToLower(path.Ext(e.Name))]:
		if s.peek.view.Draws(e) {
			return b, false, "image"
		}
		return b, false, "binary"
	}
	b, hit = s.svc.CachedBlob(s.blobQuery(e))
	if hit {
		return b, true, "hit"
	}
	return b, false, "miss"
}

func (s *Section) emptyPeek() string {
	if s.tree == nil {
		return "No repository selected"
	}
	return ""
}

// notRead is what the peek says of a file that is not in the cache.
func (s *Section) notRead() string {
	text := "Not read yet."
	if k := s.keys.Tree.Open.Help().Key; k != "" {
		text += " Press " + k + " to open it."
	}
	return text
}

// dirText is what the peek says of a folder: how many entries its cached
// listing has, or nothing but its name.
func (s *Section) dirText(e core.TreeEntry) string {
	if t, ok := s.svc.CachedTree(filesvc.TreeQuery{Repo: s.repo, Ref: e.SHA}); ok {
		return strconv.Itoa(len(t.Entries)) + " entries"
	}
	return e.Path
}

var _ ui.Splitter = (*Section)(nil)
