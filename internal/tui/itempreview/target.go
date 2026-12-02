package itempreview

import (
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
)

// TargetOf names the item of a row of a tree, when it has a preview to read.
func TargetOf(it dev.Item) (core.Target, bool) {
	t, _, ok := rowTarget(it)
	return t, ok
}
