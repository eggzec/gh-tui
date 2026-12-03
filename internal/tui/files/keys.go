package files

import (
	"charm.land/bubbles/v2/key"

	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/bubbles/treeview"
)

// KeyMap holds the keys of the section. It implements help.KeyMap.
type KeyMap struct {
	Refresh key.Binding
	// ResetBase shows the head of the default branch again, once the
	// files show another base.
	ResetBase key.Binding
	// ScrollOtherDown and ScrollOtherUp scroll the preview beside the zoomed
	// tree, which has not the focus.
	ScrollOtherDown key.Binding
	ScrollOtherUp   key.Binding
	// Tree moves through the files and expands directories.
	Tree treeview.KeyMap
}

// ctxPane is the context of the keys of the file tree.
const ctxPane = "files"

func newKeyMap(keys config.Keymap) KeyMap {
	files := ui.In(keys, ctxPane)
	tk := treeview.NewKeyMap(files)
	// A preview opens a file; a directory folds with the expand and
	// collapse keys, and the preview key leaves it as it is.
	tk.Open = files.Binding("global.select", "preview")
	return KeyMap{
		Refresh:   files.Binding("global.refresh", "refresh"),
		ResetBase: files.Binding("reset_base", "back to head"),
		Tree:      tk,

		ScrollOtherDown: files.Binding("scroll_other_down", "scroll preview down"),
		ScrollOtherUp:   files.Binding("scroll_other_up", "scroll preview up"),
	}
}

// own returns the keys of the section itself, in the order it matches
// them.
func (k KeyMap) own() []key.Binding {
	return []key.Binding{k.Refresh, k.ResetBase, k.ScrollOtherDown, k.ScrollOtherUp}
}

// ShortHelp returns the bindings for the short help view.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Tree.Up, k.Tree.Down, k.Tree.Expand, k.Tree.Collapse, k.Tree.ToggleAll, k.Tree.Open, k.Refresh, k.ResetBase}
}

// FullHelp returns the bindings for the full help view.
func (k KeyMap) FullHelp() [][]key.Binding {
	return append(k.Tree.FullHelp(), k.own())
}
