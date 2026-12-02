package files

import (
	"slices"
	"testing"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/diffview"
)

// The tree draws the folders of a level before its files, and the diff steps
// through the files in that same order.
func TestTreeOrderIsTheDiffOrder(t *testing.T) {
	fs := []core.CommitFile{{Path: "a.go"}, {Path: "dir/x.go"}, {Path: "b.go"}}
	var got []string
	for _, r := range Tree(fs, 0, opts("unicode", 60)) {
		if r.Kind == KindFile {
			got = append(got, r.ID)
		}
	}
	want := []string{FileID("dir/x.go"), FileID("a.go"), FileID("b.go")}
	if !slices.Equal(got, want) {
		t.Errorf("tree files = %q, want %q", got, want)
	}
	order := diffview.Order(fs)
	if !slices.Equal(order, []string{"dir/x.go", "a.go", "b.go"}) {
		t.Errorf("diff order = %q, want the tree's", order)
	}
}
