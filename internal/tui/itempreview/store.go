package itempreview

import (
	"context"
	"errors"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/eggzec/gh-tui/internal/core"
)

var storeIDs atomic.Int64

// key names an item: issues and pull requests of a repository share their
// numbers, so the number is enough.
type key struct {
	repo core.RepoRef
	n    int
}

func keyOf(t core.Target) key { return key{t.Repo, t.Number} }

type entry struct {
	p core.ItemPreview
}

// gkey names one read: a group of one item.
type gkey struct {
	k key
	g group
}

// Store holds the previews of issues and pull requests by identity, and reads
// what a caller needs of them. Its state changes only on the UI goroutine: the
// reads run in commands and come back as messages for Update. It is used by
// pointer.
type Store struct {
	id     int64
	parent context.Context
	ctx    context.Context
	cancel context.CancelFunc
	gen    int

	r         Reader
	commits   CommitsReader
	refs      ReferencesReader
	providers []Provider
	auto      bool
	capacity  int

	items map[key]*entry
	// order lists the keys oldest first, for eviction.
	order []key
	// wants is what callers asked of each item, so that a group waiting on
	// another starts when that lands.
	wants map[key]core.Fields
	// flying holds the reads out, and failed those that failed, which are
	// read again after Retry.
	flying  map[gkey]bool
	failed  map[gkey]bool
	// older holds the reads that brought a head older than the one seeded and
	// were dropped; asking again would bring the same, so they wait for a
	// retry, a restart or a newer seed.
	older   map[gkey]bool
	version int
}

// New returns a Store. Without a reader it reads nothing.
func New(opts ...Option) *Store {
	s := &Store{
		id: storeIDs.Add(1), parent: context.Background(), auto: true, capacity: defaultCapacity,
		items: map[key]*entry{}, wants: map[key]core.Fields{},
		flying: map[gkey]bool{}, failed: map[gkey]bool{}, older: map[gkey]bool{},
	}
	for _, o := range opts {
		o(s)
	}
	s.ctx, s.cancel = context.WithCancel(s.parent)
	return s
}

// ID is what the messages of the store carry.
func (s *Store) ID() int64 { return s.id }

// Version changes whenever something is merged into an item.
func (s *Store) Version() int { return s.version }

// Get returns what the store holds of t: a copy, zero when it is unknown.
func (s *Store) Get(t core.Target) core.ItemPreview {
	e, ok := s.items[keyOf(t)]
	if !ok {
		return core.ItemPreview{}
	}
	return e.p
}

// entry returns the item of t, adding it and dropping the oldest idle one when
// the store is full.
func (s *Store) entry(t core.Target) *entry {
	k := keyOf(t)
	if e, ok := s.items[k]; ok {
		if e.p.Target.Kind == "" {
			e.p.Target.Kind = t.Kind
		}
		return e
	}
	e := &entry{p: core.ItemPreview{Target: t}}
	s.items[k] = e
	s.order = append(s.order, k)
	for i := 0; len(s.items) > s.capacity && i < len(s.order); {
		old := s.order[i]
		if old == k || s.busy(old) {
			i++
			continue
		}
		delete(s.items, old)
		delete(s.wants, old)
		for g := range numGroups {
			delete(s.failed, gkey{old, g})
		}
		s.order = append(s.order[:i], s.order[i+1:]...)
	}
	return e
}

// busy reports whether a read of the item is out.
func (s *Store) busy(k key) bool {
	for g := range numGroups {
		if s.flying[gkey{k, g}] {
			return true
		}
	}
	return false
}

// Seed merges what the host already knows of an item. A head that is newer
// than the one held drops the other parts, so they are read again.
func (s *Store) Seed(p core.ItemPreview) {
	e := s.entry(p.Target)
	before, head := e.p.Has(), e.p.Head
	if p.Head.Loaded && e.p.Head.Loaded && p.Head.Value.UpdatedAt.After(e.p.Head.Value.UpdatedAt) {
		e.p = core.ItemPreview{Target: e.p.Target}
		before = 0
		for g := range numGroups {
			delete(s.older, gkey{keyOf(p.Target), g})
		}
	}
	e.p.Merge(p)
	if e.p.Has() != before || e.p.Head != head {
		s.version++
	}
}

// merge takes what a patch brings.
func (s *Store) merge(e *entry, p core.ItemPreview) {
	e.p.Merge(p)
	s.version++
}

// Ensure fills what is missing of needs for t, and returns the command of the
// reads that remain. Each part comes from the store, the providers, the
// reader's cache, and then a read, in that order.
func (s *Store) Ensure(t core.Target, needs core.Fields) tea.Cmd {
	e := s.entry(t)
	k := keyOf(t)
	s.wants[k] |= needs
	s.fill(e, needs)
	return s.start(e, needs)
}

// fill takes the missing parts of needs from what needs no read.
func (s *Store) fill(e *entry, needs core.Fields) {
	t := e.p.Target
	for _, prov := range s.providers {
		miss := needs &^ e.p.Has()
		if miss == 0 {
			return
		}
		if p, ok := prov(t); ok {
			if q := only(p, miss); q.Has() != 0 {
				s.merge(e, q)
			}
		}
	}
	if s.r == nil {
		return
	}
	switch t.Kind {
	case core.KindIssue:
		if needs&^e.p.Has()&issueFields != 0 {
			if v, ok := s.r.CachedIssue(t); ok {
				s.merge(e, only(core.ItemFromIssue(v), needs&^e.p.Has()))
			}
		}
	case core.KindPull:
		if needs&^e.p.Has()&pullFields != 0 {
			if v, ok := s.r.CachedPull(t); ok {
				s.merge(e, only(core.ItemFromPull(v), needs&^e.p.Has()))
			}
		}
		if needs&^e.p.Has()&core.FieldCommits != 0 && s.commits != nil && e.p.Pull.Loaded {
			if v, ok := s.commits.CachedCommits(t, e.p.Pull.Value.HeadSHA); ok {
				s.merge(e, core.ItemPreview{Target: t, Commits: core.Known(core.CommitList{Items: v.Commits, Capped: v.Capped})})
			}
		}
	}
}

// start returns the reads of the groups that fill a missing part of needs, and
// are neither out nor failed, with what they depend on loaded.
func (s *Store) start(e *entry, needs core.Fields) tea.Cmd {
	if !s.auto {
		return nil
	}
	k := keyOf(e.p.Target)
	var cmds []tea.Cmd
	for g := range numGroups {
		gk := gkey{k, g}
		if !g.forKind(e.p.Target.Kind) || g.fills()&needs&^e.p.Has() == 0 ||
			s.flying[gk] || s.failed[gk] || s.older[gk] || !s.ready(g, e) {
			continue
		}
		s.flying[gk] = true
		cmds = append(cmds, s.read(g, e))
	}
	return tea.Batch(cmds...)
}

// Loading reports whether a read that brings f of t is out.
func (s *Store) Loading(t core.Target, f core.Fields) bool {
	for g := range numGroups {
		if g.fills()&f != 0 && s.flying[gkey{keyOf(t), g}] {
			return true
		}
	}
	return false
}

// Failed reports whether a read that brings f of t failed.
func (s *Store) Failed(t core.Target, f core.Fields) bool {
	for g := range numGroups {
		if g.fills()&f != 0 && s.failed[gkey{keyOf(t), g}] {
			return true
		}
	}
	return false
}

// Restart cancels the reads out and sets the context that new ones run with.
// A read that was canceled counts as no failure, and one that still succeeds
// is merged.
func (s *Store) Restart(ctx context.Context) {
	s.cancel()
	s.parent = ctx
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.gen++
	clear(s.flying)
	clear(s.older)
}

// Handles reports whether msg is a read of this store.
func (s *Store) Handles(msg tea.Msg) bool {
	m, ok := msg.(fetchedMsg)
	return ok && m.id == s.id
}

// Update merges what a read brought, though the cursor has moved on since,
// and returns the reads that the new parts allow.
func (s *Store) Update(msg tea.Msg) tea.Cmd {
	m, ok := msg.(fetchedMsg)
	if !ok || m.id != s.id {
		return nil
	}
	gk := gkey{keyOf(m.t), m.g}
	current := m.gen == s.gen
	if current {
		delete(s.flying, gk)
	}
	if m.err != nil {
		canceled := errors.Is(m.err, context.Canceled) || s.ctx.Err() != nil || !current
		if !canceled {
			s.failed[gk] = true
			s.version++
		}
		return nil
	}
	e, ok := s.items[gk.k]
	if !ok {
		return nil
	}
	// A read that began before a newer head was seeded brings older parts.
	if m.patch.Head.Loaded && e.p.Head.Loaded && m.patch.Head.Value.UpdatedAt.Before(e.p.Head.Value.UpdatedAt) {
		if current {
			s.older[gk] = true
		}
		return nil
	}
	s.merge(e, m.patch)
	return s.start(e, s.wants[gk.k])
}

// Retry forgets the reads that failed, so that they are made again.
func (s *Store) Retry() {
	clear(s.failed)
	clear(s.older)
	s.version++
}
