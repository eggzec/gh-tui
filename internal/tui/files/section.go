// Package files is the Files section: the tree of the selected repository,
// listed whole in one request so that directories expand at once, whose
// files open in a preview over the screen or in the browser. The tree shows
// the head of the default branch, or the base a ui.BaseMsg sets, such as a
// branch or an older commit chosen in the history.
package files

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/obs"
	filesvc "github.com/eggzec/gh-tui/internal/service/files"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keyhelp"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
	"github.com/eggzec/gh-tui/pkg/bubbles/toast"
	"github.com/eggzec/gh-tui/pkg/bubbles/treeview"
)

// Section shows the files of the selected repository. Create one with
// [New].
type Section struct {
	ctx  context.Context
	svc  Service
	keys KeyMap
	// rawKeys are the configured keys, for the pagers of the previews.
	rawKeys config.Keymap
	// finderKeys are the keys of the file finder, which the section
	// opens.
	finderKeys finderKeys

	repo core.RepoRef
	// host is the web host of the user's GitHub, for the links it opens.
	host string
	// ref is the base the files are shown at, a branch or a commit SHA,
	// or empty for the head of the default branch.
	ref string
	// tree lists the files of repo from src, and is nil until a repository
	// is selected. treeCtx bounds its loads, and cancelTree cancels them
	// when another repository is selected. started reports whether its
	// first load was sent.
	tree       *treeview.Model
	src        *source
	started    bool
	treeCtx    context.Context
	cancelTree context.CancelFunc
	// idx is the listing the section last reacted to, and warned reports
	// whether it said that the listing of repo is truncated.
	idx    *index
	warned bool
	// voice words the errors of the tree and the finder.
	voice ui.Voice
	// rawMarkdown shows markdown files as their source, rather than
	// rendered, from the next preview on: files.markdown.
	rawMarkdown bool
	// images draws the image files the preview opens, where they are drawn.
	images *ui.Images
	// links confirms the references the markdown files name.
	links *ui.Autolinks

	// finder finds a file of the listing of src, once opened, and
	// findPreview is whether it shows the content of the selected file
	// when there is room. baseLabel names the base, if one is set.
	finder      *finderModal
	findPreview bool
	baseLabel   string
	// recent holds the paths of the files opened in each repository, the
	// most recent first, so that the finder offers them first.
	recent map[string][]string

	// prefetch is what is read ahead. ahead reads the files around the
	// cursor of the tree, and dirs the listings of the folders around it.
	// slots bound their reads, and the finder's, with those of other pages.
	prefetch prefetch
	ahead    *ui.Ahead[filesvc.BlobQuery]
	dirs     *ui.Ahead[filesvc.TreeQuery]
	slots    *ui.Slots

	// peek is the passive preview beside the zoomed tree.
	peek *peek
	// peekFocus is whether the peek has the focus, and takes the scroll keys.
	peekFocus bool

	width, height int
	focused       bool
	theme         ui.Theme
	styles        treeview.Styles
	// icons are the glyphs of files, and fileIcons renders them in the
	// theme.
	icons     ui.Icons
	fileIcons *fileIcons
	// blank is the tree with no rows that draws the state shown before a
	// repository is selected, and hint what it tells the user to do.
	blank treeview.Model
	hint  string
}

// New returns the section, which reads the files from svc and takes its
// keys from the configured keys. ctx bounds its requests.
func New(ctx context.Context, svc Service, keys config.Keymap, opts ...Option) *Section {
	s := &Section{
		ctx:         ctx,
		svc:         svc,
		keys:        newKeyMap(keys),
		rawKeys:     keys,
		finderKeys:  newFinderKeys(keys),
		styles:      treeview.DefaultStyles(true),
		icons:       ui.NewIcons(config.Default().UI.Icons),
		voice:       ui.NewVoice(keys, ""),
		findPreview: config.Default().Files.Finder.Preview,
		rawMarkdown: config.Default().Files.Markdown == config.MarkdownRaw,
		recent:      map[string][]string{},
		prefetch:    noPrefetch(),
	}
	for _, opt := range opts {
		opt(s)
	}
	// Bubbles copy the voice, and read the icons through it.
	s.voice.Icons = &s.icons
	s.newAheads()
	s.peek = s.newPeek()
	s.fileIcons = newFileIcons(s.icons, s.theme)
	s.hint = "Search for a repository to browse its files."
	if k := ui.Binding(keys, config.ActionSearch, "search").Help().Key; k != "" {
		s.hint = "Press " + k + " to search for one."
	}
	s.blank = treeview.New(treeview.Rows(nil),
		treeview.WithStyles(s.styles),
		treeview.WithSize(s.width, s.height),
		treeview.WithEmpty("No repository selected", s.hint),
	)
	if s.repo != (core.RepoRef{}) {
		s.newTree(s.repo, "")
	}
	return s
}

// newTree replaces the tree with one of the files of repo at ref, and
// cancels the loads of the old one. The new tree loads nothing until it is
// started.
func (s *Section) newTree(repo core.RepoRef, ref string) {
	if s.cancelTree != nil {
		s.cancelTree()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	src := newSource(s.svc, s.host, repo, ref)
	// The tree retries a failed load with the key that expands.
	v := s.voice
	v.Retry = s.keys.Tree.Expand
	t := treeview.New(src.source(),
		treeview.WithContext(ctx),
		treeview.WithExpandAllLimits(expandAllNodes, expandAllDepth),
		treeview.WithKeyMap(s.keys.Tree),
		treeview.WithStyles(s.styles),
		treeview.WithSize(s.width, s.height),
		treeview.WithFocused(s.focused),
		treeview.WithEmpty(ui.None("files"), ""),
		treeview.WithIcons(s.fileIcons.node),
		treeview.WithErrorText(ui.ErrorText("load the files", repo.String(), v)),
	)
	s.repo, s.ref, s.tree, s.src, s.started = repo, ref, &t, src, false
	s.treeCtx, s.cancelTree = ctx, cancel
	s.idx, s.warned = nil, false
	s.resetAheads(ctx)
	s.baseLabel = ""
	if s.finder != nil {
		s.finder.close()
		s.finder = nil
	}
}

// The limits of an expand-all while the tree comes from the listing, where
// it costs no requests. They keep the view usable in a huge repository.
const (
	expandAllNodes = 5000
	expandAllDepth = 64
)

// listingMsg reports that the listing of src was read again for a
// refresh.
type listingMsg struct {
	src *source
}

// start sends the first load of the tree, once.
func (s *Section) start() tea.Cmd {
	if s.tree == nil || s.started {
		return nil
	}
	s.started = true
	return s.tree.Init()
}

// Title returns the title of the section.
func (s *Section) Title() string {
	return ui.FilesTitle
}

// Init loads the top-level files, if a repository is selected.
func (s *Section) Init() tea.Cmd {
	return s.start()
}

// Update follows the selected repository and handles the section's keys;
// everything else goes to the tree. It then reacts to a listing the tree
// has read, and to the cursor moving.
func (s *Section) Update(msg tea.Msg) tea.Cmd {
	cmd := s.update(msg)
	s.updatePeek(msg)
	if s.tree == nil {
		s.syncPeek(syncMoved)
		return cmd
	}
	cmd = tea.Batch(cmd, s.observe(), s.readAhead())
	// What changes the cache or the look draws the peek again.
	switch msg.(type) {
	case ui.SettingsMsg:
		s.syncPeek(syncLook)
	case ui.AheadMsg, ui.OnlineMsg, ui.ImagesMsg, ui.SyncMsg:
		s.syncPeek(syncCache)
	default:
		s.syncPeek(syncMoved)
	}
	return cmd
}

func (s *Section) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case ui.RepoMsg:
		// Selecting a repository shows the head of its default branch.
		if s.tree != nil && msg.Repo.Same(s.repo) && s.ref == "" {
			return nil
		}
		s.newTree(msg.Repo, "")
		return s.start()
	case ui.BaseMsg:
		if s.tree == nil || !msg.Repo.Same(s.repo) || msg.Ref == s.ref {
			return nil
		}
		s.newTree(s.repo, msg.Ref)
		s.baseLabel = cmp.Or(msg.Label, shortRef(msg.Ref))
		return s.start()
	case ui.SettingsMsg:
		s.configure(msg.Config)
		return nil
	case ui.OnlineMsg:
		// A rate limit is the token's, and has lifted unless one holds.
		if !msg.Limited {
			s.ahead.Resume()
			s.dirs.Resume()
		}
		// The tree reads again its top level, or the open branches,
		// that failed. What GitHub refused seldom shows in a tree. A
		// listing kept while GitHub couldn't be reached, or rate
		// limited the read, didn't fail, so it is read again too.
		if s.tree == nil {
			return nil
		}
		if x := s.idx; s.started && x != nil && (x.offline || x.limited) {
			// Reloading reads the listing once, and loads again every
			// open branch, what failed too.
			return s.tree.Reload()
		}
		return s.tree.Retry()
	case ui.AheadMsg:
		return tea.Batch(s.ahead.Rested(msg), s.dirs.Rested(msg))
	case listingMsg:
		if s.tree == nil || msg.src != s.src {
			return nil
		}
		if s.tree.Err("") != nil {
			// A top level that failed is read again by a retry.
			return s.tree.Retry()
		}
		return s.tree.Reload()
	case ui.SyncMsg:
		// A ref of the repository moved, such as after a force-push, and
		// its new listing is cached already.
		if msg.Err != nil || s.tree == nil || !s.started || msg.Key != filesvc.SyncKey(s.repo) {
			return nil
		}
		return s.reload()
	case treeview.OpenMsg:
		if s.tree == nil || msg.Tree != s.tree.ID() {
			return nil
		}
		return s.preview(msg.Node)
	case ui.OpenFileMsg:
		return s.previewFile(msg)
	case tea.KeyPressMsg:
		if s.Capturing() {
			return s.peek.view.Press(msg)
		}
		if cmd, ok := s.press(msg); ok {
			return cmd
		}
	}
	if s.tree == nil {
		return nil
	}
	var cmd tea.Cmd
	*s.tree, cmd = s.tree.Update(msg)
	return cmd
}

// press handles the section's own keys and reports whether msg was one.
func (s *Section) press(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if s.tree == nil || !s.focused {
		return nil, false
	}
	switch {
	case keymap.Matches(msg, s.keys.Refresh):
		return s.refresh(), true
	case s.ref != "" && keymap.Matches(msg, s.keys.ResetBase):
		return ui.ResetBase(s.repo), true
	case s.peekShown() && keymap.Matches(msg, s.keys.ScrollOtherDown):
		return s.peek.view.Scroll(true), true
	case s.peekShown() && keymap.Matches(msg, s.keys.ScrollOtherUp):
		return s.peek.view.Scroll(false), true
	case keymap.Matches(msg, s.keys.Tree.Expand):
		// Opening a fold is the tree's, but a file has none: it opens.
		if n, ok := s.tree.Selected(); ok && !n.Branch {
			return s.preview(n), true
		}
	}
	return nil, false
}

// refresh asks GitHub whether the listing changed, and then reloads the
// tree from it, keeping what is expanded. Reloading waits for the listing
// so that every directory comes from the same one.
func (s *Section) refresh() tea.Cmd {
	s.svc.Invalidate(s.repo)
	// A refresh tries again the reads ahead that failed lately.
	s.ahead.Resume()
	s.dirs.Resume()
	if f := s.finder; f != nil {
		f.ahead.Resume()
	}
	return s.reload()
}

// reload reads the listing and then reloads the tree from it, keeping what
// is expanded.
func (s *Section) reload() tea.Cmd {
	src, ctx := s.src, s.treeCtx
	return func() tea.Msg {
		ctx, end := obs.Begin(ctx, "files.listing")
		// A failed read shows in the tree, whose root reads it again.
		_, err := src.load(ctx)
		end(err, "span", "tui", "repo", src.repo.String())
		return listingMsg{src: src}
	}
}

// observe reacts to a listing the tree read since the last call. A
// truncated listing is read one directory at a time, with a request each,
// so an expand-all goes back to the tree's cautious limits.
func (s *Section) observe() tea.Cmd {
	x := s.src.current()
	if x == nil || x == s.idx {
		return nil
	}
	s.idx = x
	if f := s.finder; f != nil {
		switch {
		case f.sha == "":
			f.sha = x.sha
		case f.sha != x.sha:
			// The listing changed, so the next finder lists it again. One
			// that is open keeps what it shows.
			s.finder = nil
		}
	}
	if !x.truncated {
		s.tree.SetExpandAllLimits(expandAllNodes, expandAllDepth)
		return nil
	}
	s.tree.SetExpandAllLimits(treeview.DefaultExpandAllNodes, treeview.DefaultExpandAllDepth)
	if s.warned {
		return nil
	}
	s.warned = true
	return ui.Notify(toast.Info, s.repo.String()+" is too large to list at once, so folders load as you open them.")
}

// preview opens the file of n in a modal. A submodule has no content in
// this repository, so it is only named.
func (s *Section) preview(n treeview.Node) tea.Cmd {
	e, ok := entryOf(n)
	if !ok {
		return nil
	}
	if e.Dir() {
		return nil
	}
	if e.Submodule() {
		text := e.Path + " is a submodule, with its files in another repository."
		return ui.Notify(toast.Info, text)
	}
	return s.open(e, nil)
}

// open previews the file of e in a modal, which opens over over, if set, and
// returns to it when it closes.
func (s *Section) open(e core.TreeEntry, over ui.Modal) tea.Cmd {
	if e.Dir() {
		// A directory's SHA names a tree, which the blob API doesn't serve.
		return nil
	}
	s.opened(e.Path)
	q := s.blobQuery(e)
	s.ahead.Opened(q)
	p := newPreview(s.ctx, s.svc, s.host, s.repo, s.ref, e, s.rawKeys, s.voice, s.icons, s.images, s.rawMarkdown)
	p.md.setLinks(s.links, p.pager)
	// The load starts only once the modal is open, and not at all if the open
	// is refused.
	return ui.OpenModalLoading(p, over, p.load())
}

// maxRecent is how many opened files the section remembers per repository.
const maxRecent = 16

// opened remembers that the file at p was opened, as the most recent.
func (s *Section) opened(p string) {
	k := strings.ToLower(s.repo.String())
	r := slices.DeleteFunc(slices.Clone(s.recent[k]), func(q string) bool { return q == p })
	r = slices.Insert(r, 0, p)
	s.recent[k] = r[:min(len(r), maxRecent)]
}

// recentFiles returns the paths of the files opened in the repository, the
// most recent first.
func (s *Section) recentFiles() []string {
	return slices.Clone(s.recent[strings.ToLower(s.repo.String())])
}

// reveal expands the directories of the file at p in the tree, moves the
// cursor to it, and focuses the section.
func (s *Section) reveal(p string) tea.Cmd {
	if s.tree == nil {
		return nil
	}
	ids := make([]string, 0, strings.Count(p, "/")+1)
	for i := range len(p) {
		if p[i] == '/' {
			ids = append(ids, p[:i])
		}
	}
	ids = append(ids, p)
	show := func() tea.Msg { return ui.ShowMsg{Title: ui.FilesTitle} }
	_, load := s.tree.Reveal(ids...)
	return tea.Batch(s.start(), load, show)
}

// shortRef shortens a commit SHA for a title, and leaves a branch as it
// is.
func shortRef(ref string) string {
	if len(ref) == 40 || len(ref) == 64 {
		return ref[:7]
	}
	return ref
}

// previewFile previews the file of msg, which may be of any repository, at
// its blob, or else found by its path at the commit of msg.Ref, on the
// first match of msg.Terms or on msg.Line. The tree keeps its repository.
// A markdown file opened on a match or a line shows as its source, which
// the match and the line are of.
func (s *Section) previewFile(msg ui.OpenFileMsg) tea.Cmd {
	if msg.Path == "" || msg.SHA == "" && msg.Ref == "" {
		return nil
	}
	e := core.TreeEntry{Path: msg.Path, Name: path.Base(msg.Path), Type: core.EntryBlob, Mode: "100644", SHA: msg.SHA}
	raw := s.rawMarkdown || len(msg.Terms) > 0 || msg.Line > 0
	p := newPreview(s.ctx, s.svc, s.host, msg.Repo, msg.Ref, e, s.rawKeys, s.voice, s.icons, s.images, raw)
	p.md.setLinks(s.links, p.pager)
	p.terms, p.line = msg.Terms, msg.Line
	return ui.OpenModalLoading(p, nil, p.load())
}

// selected returns the entry under the cursor, or the zero entry, which
// stands for the root.
func (s *Section) selected() core.TreeEntry {
	n, _ := s.tree.Selected()
	e, _ := entryOf(n)
	return e
}

// View renders the tree, or what to do before a repository is selected.
func (s *Section) View() string {
	if s.tree == nil {
		return s.blank.View()
	}
	return s.tree.View()
}

// SetSize sets the size of the tree.
func (s *Section) SetSize(width, height int) {
	s.width, s.height = max(width, 0), max(height, 0)
	if s.tree != nil {
		s.tree.SetSize(s.width, s.height)
	}
	s.blank.SetSize(s.width, s.height)
}

// SetTheme styles the tree and its icons.
func (s *Section) SetTheme(t ui.Theme) {
	s.voice.Icons = &s.icons
	s.theme = t
	s.styles = t.Tree(s.icons)
	s.fileIcons = newFileIcons(s.icons, t)
	if s.tree != nil {
		s.tree.SetStyles(s.styles)
		s.tree.SetEmpty(ui.None("files"), "")
		s.tree.SetIcons(s.fileIcons.node)
	}
	s.blank.SetStyles(s.styles)
	s.blank.SetEmpty("No repository selected", s.hint)
	s.setPeekTheme(t)
}

// Focus makes the section react to keys.
func (s *Section) Focus() {
	s.focused = true
	if s.tree != nil {
		s.tree.Focus()
	}
}

// Blur makes the section ignore keys.
func (s *Section) Blur() {
	s.focused = false
	if s.tree != nil {
		s.tree.Blur()
	}
}

// KeyLayers implements ui.Keyed: the section's own keys, with the one
// that resets the base only while there is one to reset, and then the
// tree's. Before a repository is selected, no key does anything.
func (s *Section) KeyLayers() []keyhelp.Layer {
	if s.peekFocus && s.peek != nil {
		// The zoomed preview takes the keys: the tree's don't reach the tree.
		return []keyhelp.Layer{ui.PagerLayer("preview", s.peek.view.Pager())}
	}
	k := s.keys
	k.ResetBase.SetEnabled(k.ResetBase.Enabled() && s.ref != "")
	shown := s.peekShown()
	k.ScrollOtherDown.SetEnabled(k.ScrollOtherDown.Enabled() && shown)
	k.ScrollOtherUp.SetEnabled(k.ScrollOtherUp.Enabled() && shown)
	own := keyhelp.Layer{Bindings: k.own(), Short: k.own()}
	moves := keyhelp.FromHelp("", k.Tree, false)
	if s.tree == nil {
		return []keyhelp.Layer{ui.Off(ui.MergeLayers(ctxPane, own, moves))}
	}
	return []keyhelp.Layer{ui.MergeLayers(ctxPane, own, moves)}
}

// Ref returns the base the files are shown at, a branch or a commit SHA,
// or empty for the head of the default branch.
func (s *Section) Ref() string {
	return s.ref
}
