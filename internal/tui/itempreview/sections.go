package itempreview

import (
	"fmt"
	"strings"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
	"github.com/eggzec/gh-tui/pkg/termtext"
)

// Section is one block of the preview of an item. A pager shows the sections
// it is given, in the order of the constants, and hides the ones that have
// nothing to show.
type Section int

// The sections, in the order they are drawn.
const (
	// SecHeader is the title, state, author, update time, labels, assignees,
	// blockers (issues), and branches, checks, review and changes (pull
	// requests).
	SecHeader Section = iota
	// SecBody is the description, as markdown.
	SecBody
	// SecCommits is the commits of a pull request.
	SecCommits
	// SecReferencedBy is the pull requests that reference an issue.
	SecReferencedBy
	// SecComments is the last comments, then the thread when it is read.
	SecComments
)

// shownCommits is how many commits the commits section lists before it ends
// with an ellipsis row.
const shownCommits = 10

// Full is every section.
var Full = []Section{SecHeader, SecBody, SecCommits, SecReferencedBy, SecComments}

// Needs is the parts of an item's preview that the section reads.
func (s Section) Needs(pull bool) core.Fields {
	switch s {
	case SecHeader:
		f := core.FieldHead | core.FieldLabels | core.FieldAssignees
		if pull {
			return f | core.FieldPull | core.FieldReviews | core.FieldChecks
		}
		return f | core.FieldBlockers
	case SecBody:
		return core.FieldBody
	case SecCommits:
		if pull {
			return core.FieldCommits
		}
	case SecReferencedBy:
		if !pull {
			return core.FieldReferencedBy
		}
	case SecComments:
		return core.FieldCommentTail
	}
	return 0
}

// Needs is the parts that secs read for a pull request or an issue.
func Needs(secs []Section, pull bool) core.Fields {
	var f core.Fields
	for _, s := range secs {
		f |= s.Needs(pull)
	}
	return f
}

// markdownFunc renders markdown at a width.
type markdownFunc func(src string, width int) string

// lines draws the section of p, or nothing when it has nothing to show or its
// parts are not read yet. Comments are drawn by the pager, which holds the
// thread.
func (s Section) lines(p core.ItemPreview, o Options, md markdownFunc) []string {
	pull := p.Target.Kind == core.KindPull
	if need := s.Needs(pull); need == 0 || p.Has()&need != need {
		if s != SecHeader || !p.Head.Loaded {
			return nil
		}
	}
	switch s {
	case SecHeader:
		return headerLines(p, o)
	case SecBody:
		if strings.TrimSpace(p.Body.Value) == "" {
			return nil
		}
		return strings.Split(md(p.Body.Value, o.Width), "\n")
	case SecCommits:
		return commitLines(p.Commits.Value, o)
	case SecReferencedBy:
		return referencedByLines(p.ReferencedBy.Value, p.Target.Repo, o)
	case SecComments:
	}
	return nil
}

// headerLines is the facts about the item: what the compact preview shows,
// then who is assigned and when it last changed.
func headerLines(p core.ItemPreview, o Options) []string {
	var out []string
	if p.Target.Kind == core.KindPull {
		out = pullHeader(pullOf(p), o)
	} else {
		out = issueHeader(issueOf(p), o)
	}
	st := o.Styles
	if as := p.Assignees.Value; len(as) > 0 {
		names := make([]string, len(as))
		for i, a := range as {
			names[i] = ui.OneLine(a)
		}
		out = append(out, termtext.Truncate("assigned to "+strings.Join(names, ", "), o.Width, st.Glyphs.Ellipsis))
	}
	if at := p.Head.Value.UpdatedAt; !at.IsZero() {
		out = append(out, "updated "+ui.AgoProse(at, o.Now))
	}
	return out
}

// commitLines lists the first commits of a pull request, one per line, ending
// with an ellipsis row that counts the rest.
func commitLines(c core.CommitList, o Options) []string {
	if len(c.Items) == 0 {
		return nil
	}
	st := o.Styles
	out := []string{st.Bold(plural(len(c.Items), "commit"))}
	for i := range min(len(c.Items), shownCommits) {
		cm := c.Items[i]
		oid := cm.OID[:min(len(cm.OID), 7)]
		head := termtext.Truncate(ui.OneLine(cm.Headline), max(o.Width-len(oid)-1, 1), st.Glyphs.Ellipsis)
		out = append(out, st.Dim(oid)+" "+head)
	}
	if more := len(c.Items) - shownCommits; more > 0 {
		out = append(out, st.Dim(fmt.Sprintf("%s %d more", st.Glyphs.Ellipsis, more)))
	}
	if c.Capped {
		out = append(out, st.Dim("the newest commits are not listed"))
	}
	return out
}

// referencedByLines lists the pull requests that reference an issue, each
// once.
func referencedByLines(refs []core.Reference, repo core.RepoRef, o Options) []string {
	seen := make(map[string]bool, len(refs))
	var uniq []core.Reference
	for i := range refs {
		r := refs[i]
		if !r.Target.HasRepo() {
			r.Target.Repo = repo
		}
		if k := r.Target.String(); !seen[k] {
			seen[k] = true
			uniq = append(uniq, r)
		}
	}
	if len(uniq) == 0 {
		return nil
	}
	return []string{o.Styles.Bold("Pull requests referencing it"), HeaderPreview(uniq, o)}
}
