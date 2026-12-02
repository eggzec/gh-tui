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

func issue(repo core.RepoRef, n int, title string, st core.State) core.Reference {
	return core.Reference{Target: core.Target{Repo: repo, Number: n, Kind: core.KindIssue}, Title: title, State: st}
}

func pull(n int, title string, st core.State, draft bool) core.Reference {
	return core.Reference{Target: core.Target{Repo: self, Number: n, Kind: core.KindPull}, Title: title, State: st, Draft: draft}
}

func fixture() core.PullLinks {
	other := core.RepoRef{Owner: "acme", Name: "lib"}
	return core.PullLinks{
		Closes: []core.LinkedIssue{
			{Issue: issue(self, 12, "Crash on empty input", core.StateOpen), Blockers: []core.Reference{issue(self, 9, "Parser rewrite", core.StateOpen)}, BlockersTotal: 3},
			{Issue: issue(other, 7, "Shared helper is slow", core.StateClosed)},
		},
		ClosesTotal: 3,
		Linked: []core.Reference{
			pull(30, "Follow-up cleanup", core.StateOpen, true),
			pull(31, "Merged sibling", core.StateMerged, false),
		},
		LinkedCapped: true,
		Mentioned: []core.Reference{
			issue(other, 4, "Same crash elsewhere", core.StateOpen),
			pull(33, "Mentions it in passing", core.StateOpen, false),
		},
		MentionedTotal:    40,
		MentionedCapped:   true,
		BlockersSupported: true,
	}
}
