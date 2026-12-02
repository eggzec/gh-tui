package itempreview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

var pagerIDs atomic.Int64

// PagerOption customizes [NewPager].
type PagerOption func(*Pager)

// WithSections sets the sections the pager shows, which default to [Full].
func WithSections(secs ...Section) PagerOption {
	return func(p *Pager) { p.secs = secs }
}

// WithHighlight sets the terms that the pager marks in what it shows.
func WithHighlight(terms ...string) PagerOption {
	return func(p *Pager) { p.hl = terms }
}

// WithStyles draws the pager and its markdown with theme and icons.
func WithStyles(theme ui.Theme, icons ui.Icons) PagerOption {
	return func(p *Pager) { p.theme, p.icons, p.styled = theme, icons, true }
}

// Pager shows one issue or pull request of a [Store] in a pager: its sections,
// read only, with search and filter. The comments are read by the pager itself,
// a page at a time, once the reader has come to the last screen. It is used by
// pointer, since it holds a pager and the comments read.
type Pager struct {
	s          *Store
	id         int64
	pg         pager.Model
	keyContext string
	secs       []Section
	hl         []string
	theme      ui.Theme
	icons      ui.Icons
	styled     bool
	styles     dev.Styles
	md         markdownFunc

	target  core.Target
	shown   bool
	opts    Options
	seen    int
	ver     int
	threads map[string]*thread
	// pos is where the pager was left on each item, which an item that comes
	// back takes up again once it has its size.
	pos  map[string]pager.Position
	want *pager.Position
}

// NewPager returns a pager that reads through s and takes its keys from the
// context keyContext of keys.
func NewPager(s *Store, keys config.Keymap, keyContext string, opts ...PagerOption) *Pager {
	look := ui.In(keys, keyContext)
	p := &Pager{
		s: s, id: pagerIDs.Add(1), keyContext: keyContext, secs: Full,
		pg:      pager.New(pager.WithKeyMap(pager.NewKeyMap(look))),
		threads: map[string]*thread{},
		pos:     map[string]pager.Position{},
	}
	for _, o := range opts {
		o(p)
	}
	if p.styled {
		p.SetStyles(p.theme, p.icons)
	}
	return p
}

func idOf(t core.Target) string { return fmt.Sprintf("%s/%s#%d", t.Repo.Owner, t.Repo.Name, t.Number) }

// Show makes t the item the pager shows, and returns the reads it needs. The
// comments of the item shown before stop being read, and resume if it comes
// back.
func (p *Pager) Show(t core.Target, o Options) tea.Cmd {
	p.opts = o
	cmds := []tea.Cmd{p.s.Ensure(t, Needs(p.secs, t.Kind == core.KindPull))}
	if !p.shown || idOf(t) != idOf(p.target) {
		p.ver++
		p.leave()
		p.target, p.shown, p.seen = t, true, p.s.Version()
		p.pg.SetRendered(idOf(t), "", p.render)
		p.pg.SetSource(p.source())
		pos := p.pos[idOf(t)]
		p.want = &pos
		cmds = append(cmds, p.pg.SetSearchAny(p.hl...))
	}
	cmds = append(cmds, p.Sync())
	return tea.Batch(cmds...)
}

// ShowText shows a text under name in place of an item, such as a note about
// why there is no preview.
func (p *Pager) ShowText(name, text string) {
	p.leave()
	p.ver++
	p.pg.SetRendered(name, text, func(int) string { return text })
}

// Clear shows nothing.
func (p *Pager) Clear() { p.ShowText("", "") }

// Target is the item the pager shows, and whether it shows one.
func (p *Pager) Target() (core.Target, bool) { return p.target, p.shown }

// Shows reports whether the pager is on the item t.
func (p *Pager) Shows(t core.Target) bool { return p.shown && idOf(t) == idOf(p.target) }

// Key names what the pager shows, or "".
func (p *Pager) Key() string {
	if !p.shown {
		return ""
	}
	return idOf(p.target)
}

// leave stops reading the comments of the item shown.
func (p *Pager) leave() {
	if !p.shown {
		return
	}
	k := idOf(p.target)
	p.pos[k] = p.pg.Position()
	if t := p.threads[k]; t != nil && t.cancel != nil {
		t.cancel()
		t.cancel, t.loading = nil, false
	}
	p.shown = false
}

// SetHighlight marks terms in what the pager shows, none to clear.
func (p *Pager) SetHighlight(terms ...string) tea.Cmd {
	p.hl = terms
	p.ver++
	return p.pg.SetSearchAny(terms...)
}

// SetSize gives the pager its size. The host calls it on a resize, before
// [Pager.Sync], so that an item that now fits starts its thread.
func (p *Pager) SetSize(width, height int) { p.pg.SetSize(width, height) }

// Draw returns the pager at the size, ending with its status line. It changes
// state, since it follows the store and takes up the position kept for the
// item, which is why the host holds the pager by pointer.
func (p *Pager) Draw(width, height int) string {
	p.pg.SetSize(width, height)
	p.sync()
	if p.want != nil {
		p.pg.SetPosition(*p.want)
		p.want = nil
	}
	return p.pg.View()
}

// Position is where the window of the pager is.
func (p *Pager) Position() pager.Position { return p.pg.Position() }

// SetPosition moves the window of the pager.
func (p *Pager) SetPosition(pos pager.Position) { p.pg.SetPosition(pos) }

// Focus gives the pager the keys, or takes them back.
func (p *Pager) Focus(on bool) {
	if on != p.pg.Focused() {
		p.ver++
	}
	if on {
		p.pg.Focus()
		return
	}
	p.pg.Blur()
}

// Capturing reports whether the pager takes every key, as it does while its
// prompt or option choice is open.
func (p *Pager) Capturing() bool { return p.pg.Capturing() }

// Pager is the pager, for the help to list its keys.
func (p *Pager) Pager() *pager.Model { return &p.pg }

// Wants reports whether msg is one of the pager's keys for moving, searching
// and filtering, which it takes before the keys of the host around it.
func (p *Pager) Wants(msg tea.KeyPressMsg) bool {
	k := p.pg.KeyMap()
	return keymap.Matches(msg, k.Up, k.Down, k.PageUp, k.PageDown, k.HalfPageUp, k.HalfPageDown,
		k.Home, k.End, k.Left, k.Right, k.Option, k.Search, k.Filter, k.Next, k.Prev)
}

// Press hands a key to the pager, and returns what it starts, which may be the
// read of the comments when the key brought the reader to the last screen.
func (p *Pager) Press(msg tea.KeyPressMsg) tea.Cmd {
	p.ver++
	var cmd tea.Cmd
	p.pg, cmd = p.pg.Update(msg)
	return tea.Batch(cmd, p.more())
}

// Scroll moves the pager a line, as its down or up key does. The host uses it
// for the keys that scroll the other pane.
func (p *Pager) Scroll(down bool) tea.Cmd {
	act := ".up"
	if down {
		act = ".down"
	}
	// The pager takes keys only while it has the focus, which the list has.
	was := p.pg.Focused()
	p.pg.Focus()
	cmd := p.Press(keymap.ActionPress(p.keyContext + act))
	if !was {
		p.pg.Blur()
	}
	return cmd
}

// Version changes when what the pager draws does: a key, a page of comments, a
// new item, what the store read or the focus.
func (p *Pager) Version() int { return p.ver + p.s.Version() }

// Handles reports whether msg is a read of comments of this pager.
func (p *Pager) Handles(msg tea.Msg) bool {
	m, ok := msg.(commentsMsg)
	return ok && m.id == p.id
}

// Update takes a page of comments that a read brought, and returns the read of
// the next while the reader is at the last screen. Other messages, such as a
// search that ran on, go to the pager.
func (p *Pager) Update(msg tea.Msg) tea.Cmd {
	p.ver++
	m, ok := msg.(commentsMsg)
	if !ok {
		var cmd tea.Cmd
		p.pg, cmd = p.pg.Update(msg)
		return tea.Batch(cmd, p.more())
	}
	t := p.threads[m.key]
	if m.id != p.id || t == nil || m.gen != t.gen {
		return nil
	}
	if t.cancel != nil {
		t.cancel()
	}
	t.loading, t.cancel = false, nil
	switch {
	case errors.Is(m.err, context.Canceled):
		// A store restart cancels the read; the item that is still shown goes on.
		if !p.shown || m.key != idOf(p.target) {
			return nil
		}
		p.refresh()
		return p.more()
	case m.err != nil:
		t.err = m.err
	default:
		t.take(m.page)
	}
	if !p.shown || m.key != idOf(p.target) {
		return nil
	}
	p.refresh()
	return p.more()
}

// SetStyles draws the pager and its markdown with theme and icons, after they
// changed.
func (p *Pager) SetStyles(theme ui.Theme, icons ui.Icons) {
	p.theme, p.icons, p.styled = theme, icons, true
	p.styles = dev.NewStyles(theme, icons)
	p.md = nil
	p.pg.SetStyles(theme.Pager(icons))
	p.refresh()
	p.ver++
}

// Retry forgets the comment reads that failed, so that they are made again
// once the reader is at the last screen.
func (p *Pager) Retry() {
	for _, t := range p.threads {
		t.err = nil
	}
	p.refresh()
	p.ver++
}

// Sync follows what changed under the pager: what the store read, and its
// size. It returns the read of the comments when the reader is at the last
// screen. The host calls it after the store took a message and after a resize.
func (p *Pager) Sync() tea.Cmd {
	p.sync()
	return p.more()
}

func (p *Pager) sync() {
	if p.seen != p.s.Version() {
		p.seen = p.s.Version()
		p.refresh()
	}
}

// refresh renders the pager again, and gives it the source that the editor
// opens, after what it shows changed.
func (p *Pager) refresh() {
	if !p.shown {
		return
	}
	// A text that fits has its end in view, and the pager follows the end it
	// finds in view when it renders again. Comments that land under the
	// description must not take the reader down to them.
	at := p.pg.Position()
	p.pg.Rerender()
	p.pg.SetPosition(at)
	p.pg.SetSource(p.source())
}

// atEnd reports whether the last line is in the window.
func (p *Pager) atEnd() bool {
	return p.pg.Height() > 0 && p.pg.Lines() > 0 && p.pg.Bottom() >= p.pg.Lines()-1
}

// more starts the read of the thread once the reader has come to the last
// screen of the item shown.
func (p *Pager) more() tea.Cmd {
	// Until the item is read, what is drawn is empty and so always at its end.
	if !p.shown || !p.shows(SecComments) || !p.s.Get(p.target).Head.Loaded || !p.atEnd() {
		return nil
	}
	return p.start()
}

func (p *Pager) shows(s Section) bool {
	return slices.Contains(p.secs, s)
}

// start fills the comments of the item shown from what is cached, then returns
// the read of the next page, unless it has them all or a read is out.
func (p *Pager) start() tea.Cmd {
	k := idOf(p.target)
	t := p.threads[k]
	if t == nil {
		t = &thread{}
		p.threads[k] = t
	}
	r, target := p.s.r, p.target
	if r == nil {
		return nil
	}
	grew := false
	for !t.done && t.pages < maxCommentPages && !t.loading && t.err == nil {
		page, ok := r.CachedComments(target, t.next)
		if !ok {
			break
		}
		t.take(page)
		grew = true
	}
	if grew {
		p.refresh()
	}
	if t.done || t.loading || t.err != nil || t.pages >= maxCommentPages || !p.s.auto {
		return nil
	}
	ctx, cancel := context.WithCancel(p.s.ctx)
	t.cancel, t.loading = cancel, true
	t.gen++
	p.refresh()
	id, gen, cursor := p.id, t.gen, t.next
	return func() tea.Msg {
		page, err := r.Comments(ctx, target, cursor)
		return commentsMsg{id: id, key: k, gen: gen, page: page, err: err}
	}
}

// source is the item as markdown, for the editor: the description, then each
// comment under a heading of its author and date.
func (p *Pager) source() string {
	rest := commentSource(p.threads[idOf(p.target)])
	parts := make([]string, 0, len(rest)+1)
	parts = append(parts, p.s.Get(p.target).Body.Value)
	return strings.Join(append(parts, rest...), "\n\n")
}

// render is the content of the pager at a width: each section, then the
// comments, apart by a blank line.
func (p *Pager) render(width int) string {
	o := p.opts
	o.Width, o.Styles = width, p.styles
	pv := p.s.Get(p.target)
	var th *thread
	if t := p.threads[idOf(p.target)]; t != nil && (len(t.items) > 0 || t.done || t.err != nil) {
		th = t
	}
	var blocks []string
	for _, sec := range p.secs {
		var lines []string
		if sec == SecComments {
			if p.s.Get(p.target).Has()&core.FieldCommentTail != 0 || th != nil {
				lines = commentLines(pv.Comments.Value, th, o, p.markdown)
			}
		} else {
			lines = sec.lines(pv, o, p.markdown)
		}
		if len(lines) > 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}
	if len(blocks) > 0 {
		return strings.Join(blocks, "\n\n")
	}
	if p.s.Failed(p.target, core.FieldHead) {
		return Nothing(o)
	}
	return Loading(o)
}

// markdown renders src at width, without the blank lines around it.
func (p *Pager) markdown(src string, width int) string {
	if p.md == nil {
		r := ui.NewMarkdown(p.theme, p.icons).Render
		p.md = func(src string, width int) string { return r(src, width) }
	}
	return strings.Trim(p.md(src, width), "\n")
}
