package fileview

import (
	"context"
	"errors"

	"github.com/eggzec/gh-tui/internal/core"
	filesvc "github.com/eggzec/gh-tui/internal/service/files"
)

// Blobs reads the file a code hit matched, by its blob.
type Blobs interface {
	// Blob returns the content of a file. A file over the preview size limit
	// fails with an error that matches core.ErrTooLarge.
	Blob(ctx context.Context, q filesvc.BlobQuery) (core.Blob, error)
}

// Reader returns what reads the whole file of a code hit, or nil when the
// hit is all its preview has.
type Reader func(h core.CodeHit) func(ctx context.Context) (string, error)

// ErrBinary tells that the file of a code hit is not text.
var ErrBinary = errors.New("binary file")

// NewReader returns the Reader that reads files from svc. A nil svc gives no
// reader, so a code hit keeps its fragments.
func NewReader(svc Blobs) Reader {
	if svc == nil {
		return nil
	}
	return func(h core.CodeHit) func(ctx context.Context) (string, error) {
		q := filesvc.BlobQuery{Repo: h.Repo, SHA: h.SHA}
		if h.SHA == "" {
			return nil
		}
		return func(ctx context.Context) (string, error) {
			b, err := svc.Blob(ctx, q)
			switch {
			case err != nil:
				return "", err
			case b.Binary:
				return "", ErrBinary
			}
			return string(b.Content), nil
		}
	}
}

// FileKey identifies the file of a code hit.
func FileKey(h core.CodeHit) string {
	return "code " + h.Repo.String() + ":" + h.Path + "@" + h.SHA
}
