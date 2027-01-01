// Package storage implements the private file adapter from detailed design 1.8.
package storage

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrTooLarge        = errors.New("file exceeds size limit")
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrInvalid         = errors.New("invalid file or storage key")
	ErrForbidden       = errors.New("file access forbidden")
	ErrUnauthenticated = errors.New("authentication required")
	ErrUnavailable     = errors.New("file unavailable")
)

type Limits struct {
	MaxBytes          int64
	AllowedExtensions []string // txt or pdf, with or without a leading dot
}

// SupportsExtension reports whether the store accepts a lowercase, dotless extension.
func SupportsExtension(ext string) bool {
	return ext == "pdf" || ext == "txt"
}

type StoredFile struct {
	Key       string
	Bytes     int64
	Digest    string // SHA-256 of the exact stored bytes
	MediaType string
}

// ReferenceGuard must serialize its decision and deletion with version-reference
// creation and pending writes. It calls remove only when NO reference or pending
// write exists. Unknown transaction outcomes must return an error without remove.
// A database adapter must provide this exclusion across processes; a bare SELECT
// followed by remove is insufficient. The callback must not call back into Store.
type ReferenceGuard interface {
	WithUnreferenced(ctx context.Context, key string, remove func() error) (removed bool, err error)
}

type Store struct {
	root     *os.Root
	mu       sync.RWMutex                              // excludes local active operations from cleanup
	copyFile func(io.Writer, io.Reader) (int64, error) // io.Copy; replaceable in package tests for disk faults
}

var tempKey = regexp.MustCompile(`^staging/[0-9a-f]{32}$`)
var objectKey = regexp.MustCompile(`^objects/[0-9a-f]{2}/[0-9a-f]{32}$`)

func New(directory string) (*Store, error) {
	if directory == "" {
		return nil, ErrInvalid
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	s := &Store{root: r, copyFile: io.Copy}
	for _, name := range []string{"staging", "objects"} {
		if err := r.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			r.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Close() error { s.mu.Lock(); defer s.mu.Unlock(); return s.root.Close() }

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	if e := r.ctx.Err(); e != nil {
		return n, e
	}
	return n, err
}

// Stage validates a bounded stream and creates a unique private temporary object.
// Original names are used only to identify the allowed extension, never as paths.
func (s *Store) Stage(ctx context.Context, originalName string, input io.Reader, limits Limits) (result StoredFile, err error) {
	return s.stage(ctx, originalName, input, limits, "")
}

func (s *Store) stage(ctx context.Context, originalName string, input io.Reader, limits Limits, reservedKey string) (result StoredFile, err error) {
	if input == nil || limits.MaxBytes <= 0 {
		return result, ErrInvalid
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(originalName), "."))
	allowed := false
	for _, candidate := range limits.AllowedExtensions {
		if ext == strings.ToLower(strings.TrimPrefix(candidate, ".")) {
			allowed = true
		}
	}
	if !allowed || !SupportsExtension(ext) {
		return result, ErrUnsupportedType
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return result, err
	}
	key := "staging/" + hex.EncodeToString(random[:])
	if reservedKey != "" {
		if !tempKey.MatchString(reservedKey) {
			return result, ErrInvalid
		}
		key = reservedKey
	}
	f, err := s.root.OpenFile(key, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return result, err
	}
	defer func() {
		f.Close()
		if err != nil {
			_ = s.root.Remove(key)
		}
	}()
	hash := sha256.New()
	reader := contextReader{ctx, input}
	n, err := s.copyFile(io.MultiWriter(f, hash), io.LimitReader(reader, limits.MaxBytes))
	if err != nil {
		return result, err
	}
	var extra [1]byte
	if count, e := io.ReadFull(reader, extra[:]); count > 0 {
		return result, ErrTooLarge
	} else if e != io.EOF {
		return result, e
	}
	if n == 0 {
		return result, ErrInvalid
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return result, err
	}
	var prefix [512]byte
	count, e := f.Read(prefix[:])
	if e != nil && e != io.EOF {
		return result, e
	}
	media := http.DetectContentType(prefix[:count])
	if ext == "pdf" {
		if media != "application/pdf" {
			return result, ErrUnsupportedType
		}
	} else {
		if !strings.HasPrefix(media, "text/plain") {
			return result, ErrUnsupportedType
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return result, err
		}
		r := bufio.NewReader(contextReader{ctx, f})
		for {
			ch, size, e := r.ReadRune()
			if e == io.EOF {
				break
			}
			if e != nil {
				return result, e
			}
			if (ch == utf8.RuneError && size == 1) || (ch < 32 && ch != '\n' && ch != '\r' && ch != '\t') {
				return result, ErrUnsupportedType
			}
		}
		media = "text/plain; charset=utf-8"
	}
	if err = f.Sync(); err != nil {
		return result, err
	}
	if err = f.Close(); err != nil {
		return result, err
	}
	return StoredFile{key, n, hex.EncodeToString(hash.Sum(nil)), media}, nil
}

// Promote atomically moves a staged file within the same filesystem. The final
// key is server-generated and never reused; a retry of a completed move fails.
func (s *Store) Promote(ctx context.Context, staged StoredFile) (StoredFile, error) {
	if !tempKey.MatchString(staged.Key) {
		return StoredFile{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return StoredFile{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	id := strings.TrimPrefix(staged.Key, "staging/")
	dir := "objects/" + id[:2]
	if err := s.root.Mkdir(dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return StoredFile{}, err
	}
	key := dir + "/" + id
	if _, err := s.root.Lstat(key); err == nil {
		return StoredFile{}, fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return StoredFile{}, err
	}
	if err := s.root.Rename(staged.Key, key); err != nil {
		return StoredFile{}, err
	}
	staged.Key = key
	return staged, nil
}

// Open is for trusted application services only. HTTP callers must use the
// version-based DownloadHandler, not accept a storage key from a request.
func (s *Store) Open(ctx context.Context, key string) (*os.File, error) {
	if !objectKey.MatchString(key) {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	f, err := s.root.Open(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, ErrUnavailable
	}
	return f, nil
}

func (s *Store) Exists(ctx context.Context, key string) (bool, error) {
	f, err := s.Open(ctx, key)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, f.Close()
}

// Discard is fail-closed: nil/failed/uncertain reference checks never delete.
func (s *Store) Discard(ctx context.Context, key string, guard ReferenceGuard) (bool, error) {
	if !tempKey.MatchString(key) && !objectKey.MatchString(key) {
		return false, ErrInvalid
	}
	if guard == nil {
		return false, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return guard.WithUnreferenced(ctx, key, func() error {
		// Database exclusion is always acquired before the local file lock,
		// matching Save's promotion order and avoiding a lock inversion.
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		err := s.root.Remove(key)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
}

// Cleanup rechecks every old candidate, including objects promoted before a
// failed/unknown database commit. The application controls retention and retries.
func (s *Store) Cleanup(ctx context.Context, before time.Time, guard ReferenceGuard) (int, error) {
	if guard == nil {
		return 0, ErrInvalid
	}
	var keys []string
	s.mu.RLock()
	err := fs.WalkDir(s.root.FS(), ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		if !d.Type().IsRegular() || (!tempKey.MatchString(key) && !objectKey.MatchString(key)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(before) {
			keys = append(keys, key)
		}
		return nil
	})
	s.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, key := range keys {
		done, err := s.Discard(ctx, key, guard)
		if err != nil {
			return removed, err
		}
		if done {
			removed++
		}
	}
	return removed, nil
}
