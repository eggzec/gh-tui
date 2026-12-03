package fileview

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/keymap"
	"github.com/eggzec/gh-tui/pkg/bubbles/pager"
)

// Image draws a file as an image in the pager's room, where the file is one
// the terminal shows. The view calls it for every file it shows, and falls
// back to the text of the pager where Draw says so.
type Image interface {
	// Set takes the file shown from now: e, whose content is b, or which
	// failed to load with err.
	Set(e core.TreeEntry, b core.Blob, err error)
	// Clear forgets the file, for a pager that shows something else.
	Clear()
	// Draw shows the file in pg as its image, or says it is on its way, and
	// reports whether pg must show the file as text instead.
	Draw(pg *pager.Model) (text bool)
	// Redraw draws an image file again, as when the images or the size
	// changed, and reports whether pg must show the file as text instead.
	Redraw(pg *pager.Model) (text bool)
	// View renders pg, or the image above its status line.
	View(pg *pager.Model) string
	// Draws reports whether e is drawn as an image, so that its owner reads
	// it although its name says it is binary.
	Draws(e core.TreeEntry) bool
	// File returns the file Set took.
	File() (core.TreeEntry, core.Blob, error)
}

// Rendering is what renders the markdown files a view shows. Every field may
// be nil.
type Rendering struct {
	// Render renders the source of the file at name.
	Render func(name, src string) pager.Render
	// LookUp starts the look-ups that a render asked for, such as the images
	// of the file.
	LookUp func() tea.Cmd
	// Height is told the rows the view has for a rendered file.
	Height func(rows int)
}

// View shows the content of one file in a pager: its image where it is one
// the terminal shows, its markdown rendered unless it shows the source, and
// the terms to highlight. It reads nothing itself: its owner gets the blob
// and hands it to Show.
type View struct {
	pg    pager.Model
	img   Image
	md    Rendering
	icons func() ui.Icons
	// ctx is the key context of the pager, for Scroll.
	ctx   string
	raw   bool
	terms []string
}

// Option configures a [View].
type Option func(*View)

// WithImage makes the view draw the files that img draws as images.
func WithImage(img Image) Option { return func(v *View) { v.img = img } }

// WithMarkdown makes the view render the markdown files it shows.
func WithMarkdown(md Rendering) Option { return func(v *View) { v.md = md } }

// WithIcons gives the glyphs of the messages the view shows, read at each
// use since the host may change them while the view lives.
func WithIcons(icons func() ui.Icons) Option { return func(v *View) { v.icons = icons } }

// WithKeyContext sets the key context of the pager, which names the actions
// that Scroll presses. It is "preview" without it.
func WithKeyContext(ctx string) Option { return func(v *View) { v.ctx = ctx } }

// New returns a view that shows files in pg.
func New(pg pager.Model, opts ...Option) *View {
	v := &View{pg: pg, ctx: "preview"}
	for _, o := range opts {
		o(v)
	}
	return v
}

// Pager returns the pager, for the help to list its keys and for what the
// view does not wrap.
func (v *View) Pager() *pager.Model { return &v.pg }

// SetStyles styles the pager. The pager renders again with
// Pager().Rerender, once the rest of the look is set.
func (v *View) SetStyles(s pager.Styles) { v.pg.SetStyles(s) }

// SetSize gives the view its size, and the markdown the rows it has.
func (v *View) SetSize(width, height int) {
	if v.md.Height != nil {
		v.md.Height(height - 1)
	}
	v.pg.SetSize(width, height)
}

// SetRaw sets whether markdown files show as their source. It takes effect
// at the next file shown.
func (v *View) SetRaw(raw bool) { v.raw = raw }

// Raw reports whether markdown files show as their source.
func (v *View) Raw() bool { return v.raw }

// SetHighlight marks the lines with any of terms, and shows the first. Show
// marks them again in each file shown. No terms clear the marks.
func (v *View) SetHighlight(terms ...string) tea.Cmd {
	v.terms = terms
	return v.pg.SetSearchAny(terms...)
}

// SetTerms sets the terms that Show and ShowText mark, without searching the
// file shown now, for a host that is about to show another.
func (v *View) SetTerms(terms ...string) { v.terms = terms }

// Focus gives the view the keys; Blur takes them.
func (v *View) Focus() { v.pg.Focus() }

// Blur stops the view reacting to keys.
func (v *View) Blur() { v.pg.Blur() }

// Focused reports whether the view reacts to keys.
func (v *View) Focused() bool { return v.pg.Focused() }

// Capturing reports whether the pager takes every key, as it does while its
// prompt is open.
func (v *View) Capturing() bool { return v.pg.Capturing() }

// Update gives the pager a message, and returns what it starts.
func (v *View) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	v.pg, cmd = v.pg.Update(msg)
	return cmd
}

// Press hands a key to the pager.
func (v *View) Press(msg tea.KeyPressMsg) tea.Cmd { return v.Update(msg) }

// Scroll moves the pager a line, as its down or up key does, whether or not
// it has the focus. The host uses it for the keys that scroll the other pane.
func (v *View) Scroll(down bool) tea.Cmd {
	act := ".up"
	if down {
		act = ".down"
	}
	// The pager takes keys only while it has the focus.
	was := v.pg.Focused()
	v.pg.Focus()
	cmd := v.Press(keymap.ActionPress(v.ctx + act))
	if !was {
		v.pg.Blur()
	}
	return cmd
}

// GoToLine scrolls to line n.
func (v *View) GoToLine(n int) { v.pg.GoToLine(n) }

// Settle renders the markdown again at its new width once a resize rests.
func (v *View) Settle() tea.Cmd { return v.pg.Settle() }

// Draw renders the view: the pager, or the image above its status line.
func (v *View) Draw() string {
	if v.img == nil {
		return v.pg.View()
	}
	return v.img.View(&v.pg)
}

// Draws reports whether the view draws e as an image, so its owner reads e
// although its name says it is binary.
func (v *View) Draws(e core.TreeEntry) bool { return v.img != nil && v.img.Draws(e) }

// Show shows e, whose content is blob, or which failed to load with err, and
// marks the terms of SetHighlight in it.
func (v *View) Show(e core.TreeEntry, blob core.Blob, err error) tea.Cmd {
	if v.img != nil {
		v.img.Set(e, blob, err)
		if !v.img.Draw(&v.pg) {
			return nil
		}
	}
	if text, ok := ui.OpenToLoadText(e.Path, err); ok {
		v.pg.SetMessage(e.Path, text)
		return nil
	}
	cmd, ok := Fill(&v.pg, e, blob, err, v.glyphs(), v.rendering())
	if ok {
		cmd = tea.Batch(cmd, v.highlight())
	}
	return tea.Batch(cmd, v.lookUp())
}

// ShowText shows text under name, and marks the terms of SetHighlight in it.
func (v *View) ShowText(name, text string) tea.Cmd {
	if v.img != nil {
		v.img.Clear()
	}
	return tea.Batch(v.pg.SetContent(name, text), v.highlight())
}

// Message shows text under name, in place of a file.
func (v *View) Message(name, text string) { v.pg.SetMessage(name, text) }

// Clear shows no file: its image goes, and the pager shows name above text,
// which may be empty.
func (v *View) Clear(name, text string) {
	if v.img != nil {
		v.img.Clear()
	}
	v.pg.SetMessage(name, text)
}

// Redraw draws the image of the file shown again, as when the images or the
// size of the view changed.
func (v *View) Redraw() tea.Cmd {
	if v.img == nil || !v.img.Redraw(&v.pg) {
		return nil
	}
	e, b, err := v.img.File()
	cmd, _ := Fill(&v.pg, e, b, err, v.glyphs(), v.rendering())
	return cmd
}

func (v *View) highlight() tea.Cmd {
	if len(v.terms) == 0 {
		return nil
	}
	return v.pg.SetSearchAny(v.terms...)
}

func (v *View) lookUp() tea.Cmd {
	if v.md.LookUp == nil {
		return nil
	}
	return v.md.LookUp()
}

func (v *View) glyphs() ui.Icons {
	if v.icons == nil {
		return ui.Icons{}
	}
	return v.icons()
}

// rendering returns what renders the markdown files shown, or nil while the
// view shows them as their source.
func (v *View) rendering() func(name, src string) pager.Render {
	if v.raw {
		return nil
	}
	return v.md.Render
}
