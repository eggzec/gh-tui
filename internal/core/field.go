package core

// Field is a value with a loaded flag, so "read and empty" differs from
// "not read yet". The zero Field is not loaded.
type Field[T any] struct {
	Value  T    `json:"value,omitzero"`
	Loaded bool `json:"loaded,omitzero"`
}

// Known returns a loaded Field holding v.
func Known[T any](v T) Field[T] {
	return Field[T]{Value: v, Loaded: true}
}

// Get returns the value and whether it is loaded.
func (f Field[T]) Get() (T, bool) {
	return f.Value, f.Loaded
}

// Or returns the value, or def when it is not loaded.
func (f Field[T]) Or(def T) T {
	if !f.Loaded {
		return def
	}
	return f.Value
}

// Take replaces f with g when g is loaded.
func (f *Field[T]) Take(g Field[T]) {
	if g.Loaded {
		*f = g
	}
}
