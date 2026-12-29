package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var ctx = context.Background()

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func save(t *testing.T, s *Store, body string) StoredFile {
	t.Helper()
	file, err := s.Stage(ctx, "report.txt", strings.NewReader(body), Limits{int64(len(body)), []string{"txt"}})
	if err != nil {
		t.Fatal(err)
	}
	file, err = s.Promote(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestRoundTripAndUniqueKeys(t *testing.T) {
	s := newStore(t)
	body := "课程作品\nexact bytes\r\n"
	a, b := save(t, s, body), save(t, s, body)
	if a.Key == b.Key {
		t.Fatal("duplicate key")
	}
	want := sha256.Sum256([]byte(body))
	if a.Bytes != int64(len(body)) || a.Digest != hex.EncodeToString(want[:]) {
		t.Fatal(a)
	}
	f, err := s.Open(ctx, a.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := io.ReadAll(f)
	if err != nil || string(got) != body {
		t.Fatalf("round trip %q: %v", got, err)
	}
	if ok, err := s.Exists(ctx, a.Key); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestValidationAndNoTemporaryLeaks(t *testing.T) {
	for _, tc := range []struct {
		name, filename, body string
		limit                int64
		want                 error
	}{
		{"over", "work.txt", "abcd", 3, ErrTooLarge},
		{"extension", "work.exe", "text", 10, ErrUnsupportedType},
		{"disguised PDF", "work.pdf", "ordinary text", 20, ErrUnsupportedType},
		{"binary suffix", "work.txt", strings.Repeat("a", 512) + "\x00", 600, ErrUnsupportedType},
		{"invalid UTF8", "work.txt", strings.Repeat("a", 512) + "\xff", 600, ErrUnsupportedType},
		{"empty", "work.txt", "", 10, ErrInvalid},
		{"bad limit", "work.txt", "a", 0, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			_, err := s.Stage(ctx, tc.filename, strings.NewReader(tc.body), Limits{tc.limit, []string{"txt", "pdf", "exe"}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
			status, _ := UploadError(err)
			if tc.want == ErrTooLarge && status != 413 {
				t.Fatal(status)
			}
			if tc.want == ErrUnsupportedType && status != 415 {
				t.Fatal(status)
			}
			entries, _ := os.ReadDir(filepath.Join(s.root.Name(), "staging"))
			if len(entries) != 0 {
				t.Fatal("partial upload leaked")
			}
		})
	}
}

func TestPDFAndExtensionCase(t *testing.T) {
	s := newStore(t)
	data := "%PDF-1.4\nminimal test fixture\n%%EOF"
	f, err := s.Stage(ctx, "USER.PDF", strings.NewReader(data), Limits{int64(len(data)), []string{".PDF"}})
	if err != nil || f.MediaType != "application/pdf" {
		t.Fatal(f, err)
	}
}

type interrupted struct{}

func (interrupted) Read(p []byte) (int, error) { return copy(p, "partial"), io.ErrUnexpectedEOF }
func TestUploadFailureAndCancellation(t *testing.T) {
	s := newStore(t)
	if _, err := s.Stage(ctx, "a.txt", interrupted{}, Limits{20, []string{"txt"}}); err == nil {
		t.Fatal("interrupted stream accepted")
	}
	fault := errors.New("injected write failure")
	s.copyFile = func(w io.Writer, r io.Reader) (int64, error) { _, _ = w.Write([]byte("partial")); return 7, fault }
	if _, err := s.Stage(ctx, "a.txt", strings.NewReader("content"), Limits{20, []string{"txt"}}); !errors.Is(err, fault) {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(s.root.Name(), "staging"))
	if len(entries) != 0 {
		t.Fatal("failed write left a temporary file")
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Stage(c, "a.txt", strings.NewReader("a"), Limits{1, []string{"txt"}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPromoteFailureAndTraversal(t *testing.T) {
	s := newStore(t)
	f, err := s.Stage(ctx, "../../real-name.txt", strings.NewReader("abc"), Limits{3, []string{"txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.Key, "real-name") {
		t.Fatal(f)
	}
	final, err := s.Promote(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Promote(ctx, f); err == nil {
		t.Fatal("promoted twice")
	}
	if ok, err := s.Exists(ctx, final.Key); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, key := range []string{"../secret", "objects/../secret", `C:\secret`, "/secret", "staging/abc"} {
		if _, err := s.Open(ctx, key); !errors.Is(err, ErrInvalid) {
			t.Fatalf("path accepted: %q %v", key, err)
		}
	}
	missing := "objects/aa/" + strings.Repeat("a", 32)
	if ok, err := s.Exists(ctx, missing); ok || err != nil {
		t.Fatal(ok, err)
	}
}

// This mutex models the transaction exclusion required by ReferenceGuard.
type references struct {
	mu        sync.Mutex
	protected map[string]bool
	err       error
	checks    int
}

func (r *references) WithUnreferenced(ctx context.Context, key string, remove func() error) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks++
	if r.err != nil {
		return false, r.err
	}
	if r.protected[key] {
		return false, nil
	}
	if err := remove(); err != nil {
		return false, err
	}
	return true, nil
}
func TestFailedCommitCleanupPreservesReferencesAndUnknownOutcomes(t *testing.T) {
	s := newStore(t)
	old := save(t, s, "valid original")
	orphan := save(t, s, "file written before failed DB commit")
	pending := save(t, s, "commit outcome unknown")
	refs := &references{protected: map[string]bool{old.Key: true, pending.Key: true}}
	if n, err := s.Cleanup(ctx, time.Now().Add(time.Hour), refs); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if ok, _ := s.Exists(ctx, orphan.Key); ok {
		t.Fatal("confirmed orphan retained")
	}
	for _, key := range []string{old.Key, pending.Key} {
		if ok, err := s.Exists(ctx, key); !ok || err != nil {
			t.Fatal("referenced/pending file removed", err)
		}
	}
	refs.err = errors.New("database unavailable")
	if removed, err := s.Discard(ctx, pending.Key, refs); removed || err == nil {
		t.Fatal(removed, err)
	}
	if ok, _ := s.Exists(ctx, pending.Key); !ok {
		t.Fatal("uncertain file deleted")
	}
	refs.err = nil
	delete(refs.protected, pending.Key)
	if removed, err := s.Discard(ctx, pending.Key, refs); !removed || err != nil {
		t.Fatal(removed, err)
	}
	if _, err := s.Discard(ctx, old.Key, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestCleanupAgeAndPendingUpload(t *testing.T) {
	s := newStore(t)
	stage, err := s.Stage(ctx, "draft.txt", strings.NewReader("draft"), Limits{5, []string{"txt"}})
	if err != nil {
		t.Fatal(err)
	}
	refs := &references{protected: map[string]bool{stage.Key: true}}
	if n, err := s.Cleanup(ctx, time.Now().Add(-time.Hour), refs); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := s.Cleanup(ctx, time.Now().Add(time.Hour), refs); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	delete(refs.protected, stage.Key)
	if n, err := s.Cleanup(ctx, time.Now().Add(time.Hour), refs); n != 1 || err != nil {
		t.Fatal(n, err)
	}
}

func TestCleanupWaitsForActiveWriter(t *testing.T) {
	s := newStore(t)
	started, release := make(chan struct{}), make(chan struct{})
	s.copyFile = func(w io.Writer, r io.Reader) (int64, error) { close(started); <-release; return io.Copy(w, r) }
	stageDone := make(chan error, 1)
	go func() {
		_, err := s.Stage(ctx, "a.txt", strings.NewReader("abc"), Limits{3, []string{"txt"}})
		stageDone <- err
	}()
	<-started
	cleanupDone := make(chan error, 1)
	refs := &references{protected: map[string]bool{}}
	go func() { _, err := s.Cleanup(ctx, time.Now().Add(time.Hour), refs); cleanupDone <- err }()
	select {
	case err := <-cleanupDone:
		t.Fatalf("cleanup crossed active write: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if err := <-stageDone; err != nil {
		t.Fatal(err)
	}
	if err := <-cleanupDone; err != nil {
		t.Fatal(err)
	}
}

func TestFailedPromotionKeepsPreviousFile(t *testing.T) {
	s := newStore(t)
	old := save(t, s, "old file")
	staged, err := s.Stage(ctx, "new.txt", strings.NewReader("new file"), Limits{8, []string{"txt"}})
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(staged.Key, "staging/")
	dir := "objects/" + id[:2]
	_ = s.root.Mkdir(dir, 0700)
	conflict := dir + "/" + id
	if err := s.root.Mkdir(conflict, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Promote(ctx, staged); err == nil {
		t.Fatal("promotion failure ignored")
	}
	if ok, err := s.Exists(ctx, old.Key); !ok || err != nil {
		t.Fatal("old file damaged", err)
	}
	refs := &references{protected: map[string]bool{old.Key: true}}
	if removed, err := s.Discard(ctx, staged.Key, refs); !removed || err != nil {
		t.Fatal(removed, err)
	}
}

type readerID struct{}
type fakePolicy struct {
	file  StoredFile
	err   error
	calls int
}

func (p *fakePolicy) AuthorizeRead(ctx context.Context, id int64) (AuthorizedFile, error) {
	p.calls++
	if p.err != nil {
		return AuthorizedFile{}, p.err
	}
	if ctx.Value(readerID{}) != "student-A" || id != 42 {
		return AuthorizedFile{}, ErrForbidden
	}
	return AuthorizedFile{p.file.Key, p.file.MediaType}, nil
}
func request(mux http.Handler, user string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/api/work-versions/42/file", nil)
	r = r.WithContext(context.WithValue(r.Context(), readerID{}, user))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}
func TestAuthorizedDownloadsAndRevocation(t *testing.T) {
	s := newStore(t)
	file := save(t, s, "private student work")
	policy := &fakePolicy{file: file}
	mux := http.NewServeMux()
	mux.Handle("GET /api/work-versions/{versionId}/file", DownloadHandler(s, policy))
	w := request(mux, "student-A")
	if w.Code != 200 || w.Body.String() != "private student work" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w.Header().Get("Content-Disposition") != `attachment; filename="work-42.txt"` || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Header())
	}
	for _, user := range []string{"student-B", "other-course-student"} {
		w = request(mux, user)
		if w.Code != 403 || bytes.Contains(w.Body.Bytes(), []byte("private student work")) || strings.Contains(w.Body.String(), file.Key) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	policy.err = ErrForbidden
	if w = request(mux, "student-A"); w.Code != 403 {
		t.Fatal("cached authorization reused")
	}
	policy.err = ErrUnauthenticated
	if w = request(mux, "student-A"); w.Code != 401 {
		t.Fatal(w.Code)
	}
	policy.err = nil
	policy.file.Key = "objects/aa/" + strings.Repeat("a", 32)
	if w = request(mux, "student-A"); w.Code != 503 {
		t.Fatal(w.Code)
	}
	closed := http.NewServeMux()
	closed.Handle("GET /api/work-versions/{versionId}/file", DownloadHandler(s, nil))
	if w = request(closed, "student-A"); w.Code != 403 {
		t.Fatal(w.Code)
	}
}
