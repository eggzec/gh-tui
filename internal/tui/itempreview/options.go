package itempreview

import (
	"context"

	"github.com/eggzec/gh-tui/internal/core"
)

// defaultCapacity is how many items a Store keeps before it drops the oldest
// idle one.
const defaultCapacity = 256

// Provider gives what the host already holds of an item, such as a list row or
// a search hit, without I/O. It reports false when it knows nothing of t.
type Provider func(t core.Target) (core.ItemPreview, bool)

// Option customizes [New].
type Option func(*Store)

// WithContext sets the context that the reads run with, which cancels them.
func WithContext(ctx context.Context) Option {
	return func(s *Store) { s.parent = ctx }
}

// WithReader sets what the issue and pull request reads go through.
func WithReader(r Reader) Option {
	return func(s *Store) { s.r = r }
}

// WithCommits sets the reader of the commits of a pull request. Without it
// the commits are not read, and the section stays hidden.
func WithCommits(r CommitsReader) Option {
	return func(s *Store) { s.commits = r }
}

// WithReferences sets the reader of the pull requests that refer to an issue.
// Without it the section stays hidden.
func WithReferences(r ReferencesReader) Option {
	return func(s *Store) { s.refs = r }
}

// WithProvider adds a source of parts that is asked before the reader, in the
// order the providers were given.
func WithProvider(p Provider) Option {
	return func(s *Store) { s.providers = append(s.providers, p) }
}

// AutoFetch says whether Ensure starts reads. Off, it only fills what the
// providers and the reader's cache hold.
func AutoFetch(on bool) Option {
	return func(s *Store) { s.auto = on }
}

// WithCapacity sets how many items the Store keeps.
func WithCapacity(n int) Option {
	return func(s *Store) {
		if n > 0 {
			s.capacity = n
		}
	}
}
