package storage

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
)

// AuthorizedFile is produced by a policy adapter AFTER validating the session,
// course membership and version ownership/assignment. Never bind it from JSON.
type AuthorizedFile struct{ Key, MediaType string }
type ReadPolicy interface {
	AuthorizeRead(context.Context, int64) (AuthorizedFile, error)
}

// UploadError maps adapter failures for the submission/revision HTTP handlers.
// This package never creates a submission, version or successful receipt.
func UploadError(err error) (status int, code string) {
	switch {
	case errors.Is(err, ErrTooLarge):
		return 413, "FILE_TOO_LARGE"
	case errors.Is(err, ErrUnsupportedType):
		return 415, "UNSUPPORTED_FILE_TYPE"
	case errors.Is(err, ErrInvalid):
		return 400, "VALIDATION_FAILED"
	default:
		return 500, "INTERNAL_ERROR"
	}
}

// DownloadHandler requires a session-resolving router and a live resource policy.
// It fails closed if either the store or policy is absent.
func DownloadHandler(store *Store, policy ReadPolicy) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := rand.Text()
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fail := func(status int, code string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": http.StatusText(status)})
		}
		if policy == nil || store == nil {
			fail(403, "FORBIDDEN")
			return
		}
		id, err := strconv.ParseInt(r.PathValue("versionId"), 10, 64)
		if err != nil || id <= 0 {
			fail(400, "VALIDATION_FAILED")
			return
		}
		file, err := policy.AuthorizeRead(r.Context(), id)
		if err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				fail(401, "UNAUTHENTICATED")
			} else if errors.Is(err, ErrForbidden) {
				fail(403, "FORBIDDEN")
			} else {
				fail(503, "FILE_UNAVAILABLE")
			}
			return
		}
		f, err := store.Open(r.Context(), file.Key)
		if err != nil {
			log.Printf("private file unavailable request=%s version=%d", requestID, id)
			fail(503, "FILE_UNAVAILABLE")
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			log.Printf("private file stat failed request=%s version=%d", requestID, id)
			fail(503, "FILE_UNAVAILABLE")
			return
		}
		ext := ".txt"
		if file.MediaType == "application/pdf" {
			ext = ".pdf"
		} else if file.MediaType != "text/plain; charset=utf-8" {
			fail(503, "FILE_UNAVAILABLE")
			return
		}
		w.Header().Set("Content-Type", file.MediaType)
		w.Header().Set("Content-Disposition", `attachment; filename="work-`+strconv.FormatInt(id, 10)+ext+`"`)
		http.ServeContent(w, r, "", info.ModTime(), f)
	})
}
