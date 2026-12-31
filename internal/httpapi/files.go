package httpapi

import (
	"context"
	"net/http"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
)

type WorkFileAccess interface {
	AuthorizeRead(context.Context, int64, int64) (storage.AuthorizedFile, error)
}

type workReadPolicy struct{ access WorkFileAccess }

func (p workReadPolicy) AuthorizeRead(ctx context.Context, versionID int64) (storage.AuthorizedFile, error) {
	view, ok := SessionFrom(ctx)
	if !ok || view.Restricted() || view.AccountID <= 0 {
		return storage.AuthorizedFile{}, storage.ErrUnauthenticated
	}
	return p.access.AuthorizeRead(ctx, view.AccountID, versionID)
}

// Option extends the existing router without breaking session-only callers.
type Option func(*handler)

func WithWorkFiles(store *storage.Store, access WorkFileAccess) Option {
	return func(h *handler) {
		if store != nil && access != nil {
			h.files = storage.DownloadHandler(store, workReadPolicy{access})
		}
	}
}

func (h *handler) workFile(w http.ResponseWriter, r *http.Request) {
	h.files.ServeHTTP(w, r)
}
