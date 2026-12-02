package itempreview

import (
	"context"
	"strings"

	"github.com/eggzec/gh-tui/internal/core"
	"github.com/eggzec/gh-tui/internal/tui/ui"
)

// maxCommentPages bounds how many pages of comments the pager reads by itself
// for one item.
const maxCommentPages = 10

// commentsMsg is what a read of a page of comments brought.
type commentsMsg struct {
	id   int64
	key  string
	gen  int
	page core.Page[core.Comment]
	err  error
}

// thread is the comments read so far of one item. It starts empty, and the
// pager reads it only once the reader has come to the last screen.
type thread struct {
	items   []core.Comment
	next    string
	total   int
	pages   int
	done    bool
	loading bool
	err     error
	gen     int
	cancel  context.CancelFunc
}

func (t *thread) take(p core.Page[core.Comment]) {
	t.items = append(t.items, p.Items...)
	t.next, t.done = p.Next, p.Last()
	t.total = max(t.total, p.Total)
	t.pages++
}

// commentLines draws the comments of an item: a rule, their count, then each
// under its author and age. tail is what the preview holds of the last ones,
// which is shown until the thread is read; a started thread replaces it.
func commentLines(tail core.CommentTail, t *thread, o Options, md markdownFunc) []string {
	st := o.Styles
	items, total := make([]core.PreviewComment, 0, len(tail.Items)), tail.Total
	// A thread that has read nothing yet, such as one whose first page failed,
	// leaves the tail on screen.
	if t != nil && (len(t.items) > 0 || t.done) {
		items, total = items[:0], max(t.total, len(t.items))
		for i := range t.items {
			c := &t.items[i]
			items = append(items, core.PreviewComment{Author: c.Author.Login, Body: c.Body, CreatedAt: c.CreatedAt})
		}
	} else {
		items = append(items, tail.Items...)
	}
	loading := t != nil && t.loading
	failed := t != nil && t.err != nil
	if len(items) == 0 && !loading && !failed && (t == nil || !t.done) {
		return nil
	}
	rule := st.Dim(strings.Repeat(st.Glyphs.Rule, max(o.Width, 0)))
	out := []string{rule}
	switch {
	case len(items) > 0 || t != nil && t.done:
		out = append(out, st.Bold(plural(max(total, len(items)), "comment")))
	case loading:
		out = append(out, st.Dim("loading comments"+st.Glyphs.Ellipsis))
	}
	for _, c := range items {
		out = append(out, "", commentHead(c.Author, c.CreatedAt, o), strings.Trim(md(c.Body, o.Width), "\n"))
	}
	switch {
	case t == nil:
		if total > len(items) {
			out = append(out, "", st.Dim("scroll on for the rest"))
		}
	case t.err != nil:
		out = append(out, "", st.Warn("could not read more comments: "+ui.OneLine(t.err.Error())))
	case len(items) > 0 && t.loading:
		out = append(out, "", st.Dim("loading more comments"+st.Glyphs.Ellipsis))
	case !t.done && t.pages >= maxCommentPages:
		out = append(out, "", st.Dim("more comments on GitHub"))
	}
	return out
}

// commentSource is the comments as markdown, each under a heading of its
// author and date.
func commentSource(t *thread) []string {
	if t == nil {
		return nil
	}
	parts := make([]string, 0, len(t.items))
	for i := range t.items {
		c := &t.items[i]
		head := "## " + c.Author.Login
		if !c.CreatedAt.IsZero() {
			head += ", " + c.CreatedAt.Format("2006-01-02 15:04")
		}
		parts = append(parts, head+"\n\n"+c.Body)
	}
	return parts
}
