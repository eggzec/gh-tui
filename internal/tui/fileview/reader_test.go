package fileview

import (
	"context"
	"errors"
	"testing"

	"github.com/eggzec/gh-tui/internal/core"
	filesvc "github.com/eggzec/gh-tui/internal/service/files"
)

type blobs map[string]core.Blob

func (b blobs) Blob(_ context.Context, q filesvc.BlobQuery) (core.Blob, error) {
	if c, ok := b[q.SHA]; ok {
		return c, nil
	}
	return core.Blob{}, &core.TooLargeError{Size: 5 << 20, Limit: 1 << 20}
}

func TestNewReader(t *testing.T) {
	t.Parallel()
	if NewReader(nil) != nil {
		t.Error("a nil service must give no reader")
	}
	r := NewReader(blobs{"t": {Content: []byte("text")}, "b": {Binary: true}})
	if r(core.CodeHit{}) != nil {
		t.Error("a hit without a SHA must give nothing to read")
	}
	if got, err := r(core.CodeHit{SHA: "t"})(t.Context()); got != "text" || err != nil {
		t.Errorf("text = %q, %v", got, err)
	}
	if _, err := r(core.CodeHit{SHA: "b"})(t.Context()); !errors.Is(err, ErrBinary) {
		t.Errorf("binary err = %v, want ErrBinary", err)
	}
	if _, err := r(core.CodeHit{SHA: "x"})(t.Context()); !errors.Is(err, core.ErrTooLarge) {
		t.Errorf("large err = %v, want ErrTooLarge", err)
	}
}

func TestFileKey(t *testing.T) {
	t.Parallel()
	a := FileKey(core.CodeHit{Path: "a.go", SHA: "1"})
	if a == FileKey(core.CodeHit{Path: "a.go", SHA: "2"}) || a == FileKey(core.CodeHit{Path: "b.go", SHA: "1"}) {
		t.Errorf("FileKey must tell files apart: %q", a)
	}
}
