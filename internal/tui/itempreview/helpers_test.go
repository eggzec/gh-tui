package itempreview

import (
	"github.com/eggzec/gh-tui/internal/config"
	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/prpanes/dev"
	"github.com/eggzec/gh-tui/internal/tui/ui"
)

var self = core.RepoRef{Owner: "acme", Name: "app"}

func theme() ui.Theme {
	p, err := config.Default().Palette(true)
	if err != nil {
		panic(err)
	}
	return ui.NewTheme(p, true)
}

func opts(set string) dev.Options {
	return dev.Options{Repo: self, Styles: dev.NewStyles(theme(), ui.NewIcons(set))}
}

func issue(repo core.RepoRef, n int, title string) core.Reference {
	return core.Reference{Target: core.Target{Repo: repo, Number: n, Kind: core.KindIssue}, Title: title, State: core.StateOpen}
}

func pull(n int, title string) core.Reference {
	return core.Reference{Target: core.Target{Repo: self, Number: n, Kind: core.KindPull}, Title: title, State: core.StateOpen}
}
