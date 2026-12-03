package files

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/obs"
	filesvc "github.com/eggzec/gh-tui/internal/service/files"
	"github.com/eggzec/gh-tui/internal/tui/fileview"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/confirm"
	"github.com/eggzec/gh-tui/pkg/bubbles/keyhelp"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

// resizeRest is how long rendered markdown waits at a new width, as the
// window is resized, before it renders again: long files cost tens of
// milliseconds a render, which would stutter a window being dragged.
const resizeRest = 120 * time.Millisecond

// preview shows a file in a pager, in a modal over the screen. It is opened
// for one file and closed when the pager asks.
type preview struct {
	ctx    context.Context
	cancel context.CancelFunc
	svc    Service
	host   string
	repo   core.RepoRef
	// ref is the base the file was listed at, for its page on GitHub.
	ref   string
	entry core.TreeEntry
	// back is off: the preview has no step before it, and takes the key so
	// that it does nothing.
	back key.Binding
	// view shows the file, and pager is its pager.
	view  *fileview.View
	pager *pager.Model
	// icons mark a failed load.
	icons ui.Icons
	// terms are marked in the content once it is shown. line is the line the
	// preview opens on, if set.
	terms []string
	line  int
	// failed is why the file failed to load, or nil.
	failed error
	// img draws the file as its image where it is an image file the
	// terminal shows. loaded is set once the content arrived.
	img    *fileImage
	loaded bool
	md     markdownView
	// confirm answers the question whether to load a file over the warning
	// limit, and limit is the limit the user agreed to for this file, 0 until
	// then.
	confirm confirm.KeyMap
	limit   int64
}

// entryMsg carries the entry of the file of the preview whose pager has
// the ID, found by its path.
type entryMsg struct {
	id    int64
	entry core.TreeEntry
	err   error
}

// blobMsg carries the content of the file of the preview whose pager has
// the ID, so that the results of a closed preview are ignored.
type blobMsg struct {
	id   int64
	blob core.Blob
	err  error
}

// pagerKeys returns the keys of a pager that shows a file, which has no
// editor key. The edit binding is dropped, not just unbound: a binding with
// no keys still takes the press of its action, which the command line sends.
func pagerKeys(keys config.Keymap) pager.KeyMap {
	km := pager.NewKeyMap(ui.In(keys, "preview"))
	km.Edit = key.Binding{}
	return km
}

// newPreview returns a preview of e, a file of repo at ref, whose page is
// on host, which words what went wrong with v, takes its keys from keys,
// and marks a failed load with the error glyph of ic. It draws an image
// file with images, where the terminal shows them, and shows a markdown
// file rendered unless raw is set. Its load runs under ctx until it
// closes.
func newPreview(ctx context.Context, svc Service, host string, repo core.RepoRef, ref string, e core.TreeEntry, keys config.Keymap, v ui.Voice, ic ui.Icons, images *ui.Images, raw bool) *preview {
	ctx, cancel := context.WithCancel(ctx)
	// The preview loads the file once.
	v.Retry = key.Binding{}
	pg := pager.New(pager.WithKeyMap(pagerKeys(keys)),
		pager.WithErrorText(fileErrorText(repo, v)), pager.WithResizeRest(resizeRest),
		pager.WithRenderedNotes(renderedNumbersNote, renderedChopNote))
	back := ui.In(keys, "preview").Binding("global.back", "back")
	back.SetEnabled(false)
	p := &preview{ctx: ctx, cancel: cancel, svc: svc, host: host, repo: repo, ref: ref, entry: e, back: back, icons: ic, confirm: confirm.NewKeyMap(ui.Lookup(keys, "confirm"))}
	p.md.icons = ic
	pg.SetReserve(p.md.extra)
	p.md.setFiles(ctx, svc, host, repo, ref, images)
	p.img = &fileImage{images: images, repo: repo, ellipsis: ic.Ellipsis}
	p.view = fileview.New(pg, fileview.WithImage(p.img),
		fileview.WithMarkdown(fileview.Rendering{Render: p.md.render, LookUp: p.md.lookUp, Height: p.md.setHeight}),
		fileview.WithIcons(func() ui.Icons { return p.icons }))
	p.view.SetRaw(raw)
	p.pager = p.view.Pager()
	p.view.Focus()
	return p
}

// load shows the content at once when it is cached, and fetches it
// otherwise. A file known by its path alone is found first.
func (p *preview) load() tea.Cmd {
	if p.entry.SHA == "" {
		return p.findFile()
	}
	q := filesvc.BlobQuery{Repo: p.repo, SHA: p.entry.SHA, Size: p.entry.Size, Limit: p.limit}
	if b, ok := p.svc.CachedBlob(q); ok {
		return p.show(b, nil)
	}
	svc, ctx, id := p.svc, p.ctx, p.pager.ID()
	fetch := func() tea.Msg {
		ctx, end := obs.Begin(ctx, "open.file")
		b, err := svc.Blob(ctx, q)
		end(err, "span", "tui", "repo", q.Repo.String(), "size", q.Size)
		return blobMsg{id: id, blob: b, err: err}
	}
	return tea.Batch(p.pager.SetLoading(p.entry.Path), fetch)
}

// findFile finds the entry of the file by its path, from the root of the
// commit of ref down, one directory at a time. The trees of a commit never
// change, so the service keeps them, and a second look costs nothing.
func (p *preview) findFile() tea.Cmd {
	svc, ctx, id, repo, ref, name := p.svc, p.ctx, p.pager.ID(), p.repo, p.ref, p.entry.Path
	fetch := func() tea.Msg {
		ctx, end := obs.Begin(ctx, "open.file.find")
		e, err := findEntry(ctx, svc, repo, ref, name)
		end(err, "span", "tui", "repo", repo.String(), "depth", strings.Count(name, "/")+1)
		return entryMsg{id: id, entry: e, err: err}
	}
	return tea.Batch(p.pager.SetLoading(name), fetch)
}

// errNoFile reports that a path names no file at a commit.
var errNoFile = errors.New("no such file at this commit")

// fileErrorText returns how a pager says that a file of repo failed to
// load, with v.
func fileErrorText(repo core.RepoRef, v ui.Voice) func(error) (text, hint string) {
	say := ui.ErrorText("load the file", repo.String(), v)
	return func(err error) (text, hint string) {
		if errors.Is(err, errNoFile) {
			return "No such file at this commit.", ""
		}
		return say(err)
	}
}

// findEntry returns the entry of the file at path name of the commit of
// ref, with its path from the root.
func findEntry(ctx context.Context, svc Service, repo core.RepoRef, ref, name string) (core.TreeEntry, error) {
	return walkEntry(func(q filesvc.TreeQuery) (core.Tree, error) { return svc.Tree(ctx, q) }, repo, ref, name)
}

// errNotCached reports that a directory isn't cached.
var errNotCached = errors.New("not cached")

// cachedEntry returns the entry of the file at path name of the commit of
// ref, as findEntry does, from the directories cached alone, and whether
// they held it. It does no I/O.
func cachedEntry(svc Service, repo core.RepoRef, ref, name string) (core.TreeEntry, bool) {
	e, err := walkEntry(func(q filesvc.TreeQuery) (core.Tree, error) {
		if t, ok := svc.CachedTree(q); ok {
			return t, nil
		}
		return core.Tree{}, errNotCached
	}, repo, ref, name)
	return e, err == nil
}

// walkEntry returns the entry of the file at path name of the commit of
// ref, with its path from the root, reading each directory down to it
// with tree.
func walkEntry(tree func(filesvc.TreeQuery) (core.Tree, error), repo core.RepoRef, ref, name string) (core.TreeEntry, error) {
	parts := strings.Split(strings.Trim(name, "/"), "/")
	at := ref
	for i, part := range parts {
		t, err := tree(filesvc.TreeQuery{Repo: repo, Ref: at})
		if err != nil {
			return core.TreeEntry{}, fmt.Errorf("find %s: %w", name, err)
		}
		j := slices.IndexFunc(t.Entries, func(e core.TreeEntry) bool { return e.Name == part })
		if j < 0 {
			return core.TreeEntry{}, fmt.Errorf("find %s: %w", name, errNoFile)
		}
		e := t.Entries[j]
		if i == len(parts)-1 {
			if e.Dir() || e.Submodule() {
				return core.TreeEntry{}, fmt.Errorf("find %s: %w", name, errNoFile)
			}
			e.Path = strings.Join(parts, "/")
			return e, nil
		}
		if !e.Dir() {
			return core.TreeEntry{}, fmt.Errorf("find %s: %w", name, errNoFile)
		}
		at = e.SHA
	}
	return core.TreeEntry{}, fmt.Errorf("find %s: %w", name, errNoFile)
}

// show puts the content, or why it isn't shown, in the preview.
func (p *preview) show(b core.Blob, err error) tea.Cmd {
	p.failed, p.loaded = err, true
	cmd := p.display(b, err)
	if p.text() {
		// The search starts from the line, if there is one.
		p.view.GoToLine(p.line)
		cmd = tea.Batch(cmd, p.view.SetHighlight(p.terms...))
	}
	if question, ok := ui.AskLoad(p.entry.Path, err); ok && p.limit == 0 {
		return tea.Batch(cmd, p.askLoad(question))
	}
	return cmd
}

// display shows the file, or why it isn't shown. A file over the warning
// limit is worded as the question asks, not as a view that doesn't ask says,
// since opening the file again does not load it.
func (p *preview) display(b core.Blob, err error) tea.Cmd {
	cmd := p.view.Show(p.entry, b, err)
	if _, ok := ui.AskLoad(p.entry.Path, err); ok {
		p.view.Message(p.entry.Path, ui.TooLargeText(p.entry.Path, err))
	}
	return cmd
}

// askLoad asks whether to load the file although it is over the warning
// limit. Yes reads it again with the hard limit, for this file only.
func (p *preview) askLoad(question string) tea.Cmd {
	c := confirm.Ask{Question: question, Run: func() tea.Cmd {
		p.limit = math.MaxInt64
		p.failed = nil
		return p.load()
	}}
	return ui.OpenConfirm(c, p.confirm, p.icons)
}

// text reports whether the pager shows the content of the file, which the
// terms mark, and not a message or an image.
func (p *preview) text() bool {
	return p.failed == nil && !p.img.blob.Binary && !p.entry.Symlink() && p.img.shown == shownText
}

// Raw implements ui.Sourced: whether the preview shows the source of a
// markdown file, and whether it shows one at all.
func (p *preview) Raw() (raw, ok bool) {
	return p.view.Raw(), p.renders()
}

// renders reports whether the preview shows a markdown file, which it can
// show rendered or as its source.
func (p *preview) renders() bool {
	return p.loaded && p.failed == nil && !p.img.blob.Binary && !p.entry.Symlink() && fileview.Markdown(p.entry.Path)
}

// SetRaw implements ui.Sourced: it shows the source of the markdown file
// if raw is set, and the file rendered otherwise, from the top, with the
// search shown carried over.
func (p *preview) SetRaw(raw bool) tea.Cmd {
	if !p.renders() || raw == p.view.Raw() {
		return nil
	}
	p.view.SetRaw(raw)
	query := p.pager.Query()
	// Showing the file again marks the terms again.
	cmd := p.view.Show(p.entry, p.img.blob, nil)
	if query != "" && query != strings.Join(p.terms, " ") {
		cmd = tea.Batch(cmd, p.pager.SetSearch(query))
	}
	return cmd
}

// Commands implements ui.Commanded: the file can be shown raw or
// rendered, and copied.
func (p *preview) Commands() []string { return []string{ui.CommandRaw, ui.CommandCopy} }

// Selected implements ui.Selector, for the copy command: the file the
// preview shows, at the commit its files are listed at if they are.
func (p *preview) Selected() (ui.Selection, bool) {
	sel := ui.Selection{What: "file", URL: webURL(p.host, p.repo, p.ref, p.entry), Repo: p.repo, Path: p.entry.Path, Owner: p.repo.Owner}
	if shortRef(p.ref) != p.ref {
		sel.SHA = p.ref
	}
	return sel, true
}

// Title returns the path of the file.
func (p *preview) Title() string {
	return p.entry.Path
}

// Link implements ui.Linked: the page of the file at the ref it was
// listed at.
func (p *preview) Link() string {
	return webURL(p.host, p.repo, p.ref, p.entry)
}

// Update takes the preview's content and passes the rest to the pager. The
// close key closes the preview at once while the search
// shown is the one it opened with, which the user didn't ask for.
func (p *preview) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case ui.SettingsMsg:
		msg.ReloadIcons(&p.icons)
		p.img.ellipsis = p.icons.Ellipsis
		if p.loaded && !p.text() && p.img.shown == shownText {
			// The message is drawn in the icons' words; a message has no
			// place worth keeping, unlike the text of a file.
			return p.display(p.img.blob, p.failed)
		}
		return nil
	case ui.SyncMsg:
		if !p.loaded {
			return nil
		}
		return p.md.synced(msg)
	case blobMsg:
		if msg.id != p.pager.ID() {
			return nil
		}
		return p.show(msg.blob, msg.err)
	case entryMsg:
		if msg.id != p.pager.ID() {
			return nil
		}
		if msg.err != nil {
			return p.show(core.Blob{}, msg.err)
		}
		p.entry = msg.entry
		return p.load()
	case ui.ImagesMsg:
		if !p.loaded {
			return nil
		}
		// The pictures of markdown drawn again, as they arrived, or
		// images began or stopped being drawn.
		if p.md.stale() {
			p.pager.Rerender()
		}
		return tea.Batch(p.view.Redraw(), p.md.lookUp())
	case imageEntryMsg:
		if !p.md.take(msg) {
			return nil
		}
		p.pager.Rerender()
		return p.md.lookUp()
	case pager.CloseMsg:
		if msg.ID != p.pager.ID() {
			return nil
		}
		return p.close()
	case ui.OnlineMsg:
		// The image files whose look-ups failed are looked up again.
		if p.md.online() {
			p.pager.Rerender()
		}
		// The file that failed for want of an answer is read again.
		if !ui.Unreached(p.failed) {
			return p.md.lookUp()
		}
		p.failed = nil
		return p.load()
	}
	return p.view.Update(msg)
}

// close ends the preview's reads and closes it, which shows the modal it was
// opened over.
func (p *preview) close() tea.Cmd {
	p.cancel()
	return ui.CloseModal(p)
}

// View renders the pager, or the image above the pager's status line.
func (p *preview) View() string {
	return p.view.Draw()
}

// Settle implements ui.Settler: the markdown renders again at its new
// width once the resize rests.
func (p *preview) Settle() tea.Cmd { return p.view.Settle() }

// SetSize sets the size of the pager, and fits the image, or the pictures
// of markdown, to it.
func (p *preview) SetSize(width, height int) {
	p.view.SetSize(width, height)
	if p.loaded && p.img.on {
		// The image or the loading line; neither has a command.
		_ = p.view.Redraw()
	}
}

// SetTheme styles the pager, and the markdown it renders.
func (p *preview) SetTheme(t ui.Theme) {
	p.view.SetStyles(t.Pager(p.icons))
	p.md.setTheme(t, p.icons)
	p.pager.Rerender()
}

// KeyLayers implements ui.Keyed: the pager's keys, or while the pager takes
// every key, those of its search or option.
func (p *preview) KeyLayers() []keyhelp.Layer {
	return []keyhelp.Layer{ui.PagerLayer("preview", p.pager, p.back)}
}

var _ ui.Actor = (*preview)(nil)

// Act implements ui.Actor. The quit key closes the preview, or goes back
// to the modal it was opened from, and so does the dismiss key, whatever
// search or filter is shown. The back key does nothing. Every other intent is
// the app's to refuse while it is open.
func (p *preview) Act(action string) (tea.Cmd, bool) {
	switch action {
	case ui.ActQuit, ui.ActDismiss:
		return p.close(), true
	case ui.ActBack:
		return nil, false
	}
	return nil, false
}
