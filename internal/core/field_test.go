package core

import "testing"

func TestField(t *testing.T) {
	var zero Field[int]
	if _, ok := zero.Get(); ok {
		t.Fatal("zero Field is loaded")
	}
	if got := zero.Or(5); got != 5 {
		t.Errorf("Or on unloaded = %d, want 5", got)
	}
	k := Known(0)
	if v, ok := k.Get(); !ok || v != 0 {
		t.Errorf("Known(0).Get = %d, %v", v, ok)
	}
	if got := k.Or(5); got != 0 {
		t.Errorf("Or on loaded zero = %d, want 0", got)
	}

	f := Known(1)
	f.Take(zero)
	if f.Value != 1 || !f.Loaded {
		t.Errorf("Take of unloaded changed f: %+v", f)
	}
	f.Take(Known(2))
	if f.Value != 2 {
		t.Errorf("Take of loaded = %+v", f)
	}
}
