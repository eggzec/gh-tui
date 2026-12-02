package dev

import (
	"charm.land/lipgloss/v2"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/treeview"
)

// Glyphs are the marks that the rows draw besides the state of an item.
type Glyphs struct {
	// Blocked marks what stands in the way of an issue.
	Blocked string
	// Glyphs are the marks the panes share: Separator goes between the parts
	// of a line, and Ellipsis ends a text that was cut.
	prpanes.Glyphs
	// Arrow leads from the head branch to the base, Minus goes before the
	// deleted lines, and Rule is drawn across to set the body apart.
	Arrow, Minus, Rule string
}

// newGlyphs returns the glyphs of the icon set ic.
func newGlyphs(ic ui.Icons) Glyphs {
	return Glyphs{
		Glyphs:  prpanes.GlyphsFrom(ic),
		Blocked: ic.Glyph(ui.GlyphBlocked),
		Arrow:   ic.Arrow, Minus: ic.Minus, Rule: ic.Border.Top,
	}
}

// Styles are what the rows are drawn with. Build them once, with
// [NewStyles], and again when the theme or the icons change.
type Styles struct {
	Glyphs Glyphs
	// Tree styles the tree that holds the rows.
	Tree treeview.Styles

	icons  ui.Icons
	states [ui.NumStates]lipgloss.Style
	bold   lipgloss.Style
	dim    lipgloss.Style
	warn   lipgloss.Style
	// chips draws the labels of a preview.
	chips ui.LabelChips
}

// NewStyles returns the styles for theme t and the icons ic.
func NewStyles(t ui.Theme, ic ui.Icons) Styles {
	s := Styles{
		Glyphs: newGlyphs(ic),
		Tree:   t.Tree(ic),
		icons:  ic,
		bold:   t.Tree(ic).FoldName,
		dim:    t.Subtle,
		warn:   t.Warning,
		chips:  ui.NewLabelChips(t.Subtle.Padding(0, 1), t.Dark, ic.Ellipsis, labelNameWidth),
	}
	for i := range s.states {
		s.states[i] = t.State(ui.State(i))
	}
	return s
}

// labelNameWidth is the longest label name a chip of a preview shows.
const labelNameWidth = 24

// StateWords name the states, as a preview says them.
var StateWords = [ui.NumStates]string{
	ui.IssueOpen:       "open",
	ui.IssueClosed:     "closed",
	ui.IssueNotPlanned: "not planned",
	ui.PullOpen:        "open",
	ui.PullDraft:       "draft",
	ui.PullMerged:      "merged",
	ui.PullClosed:      "closed",
}

// StateWord says the state of r, or is empty for an item that couldn't be read.
func (s Styles) StateWord(r core.Reference) string {
	if r.Problem != "" {
		return ""
	}
	if r.Target.Kind == core.KindPull {
		return StateWords[ui.PullState(r.State, r.Draft)]
	}
	return StateWords[ui.IssueState(core.Issue{State: r.State, Reason: r.Reason})]
}

// Dim draws text in the dim style.
func (s Styles) Dim(text string) string { return s.dim.Render(text) }

// Bold draws text in the bold style.
func (s Styles) Bold(text string) string { return s.bold.Render(text) }

// Warn draws text in the warning style.
func (s Styles) Warn(text string) string { return s.warn.Render(text) }

// Chip draws label l as a chip, and says how wide it is.
func (s Styles) Chip(l core.Label) (chip string, width int) { return s.chips.Get(l) }

// Glyph draws the state of r in its colour, or a dim question mark for an item
// that couldn't be read.
func (s Styles) Glyph(r core.Reference) string {
	if r.Problem != "" {
		return s.dim.Render("?")
	}
	if r.Target.Kind == core.KindPull {
		return s.state(ui.PullState(r.State, r.Draft))
	}
	return s.state(ui.IssueState(core.Issue{State: r.State, Reason: r.Reason}))
}

// state draws the glyph of state st in its colour.
func (s Styles) state(st ui.State) string {
	return s.states[st].Render(s.icons.State(st))
}
