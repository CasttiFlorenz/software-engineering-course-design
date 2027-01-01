package submission

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Receipt struct {
	ReceiptID       int64     `json:"receiptId"`
	SubmissionID    int64     `json:"submissionId"`
	AssignmentID    int64     `json:"assignmentId"`
	WorkVersionID   int64     `json:"-"`
	VersionNo       int       `json:"versionNo"`
	FileName        string    `json:"fileName"`
	FileSize        int64     `json:"fileSize"`
	SubmittedAt     time.Time `json:"submittedAt"`
	Status          string    `json:"status"`
	SealedVersionNo *int      `json:"sealedVersionNo,omitempty"`
}

type Version struct {
	WorkVersionID int64     `json:"-"`
	ReceiptID     int64     `json:"receiptId"`
	VersionNo     int       `json:"versionNo"`
	FileName      string    `json:"fileName"`
	FileSize      int64     `json:"fileSize"`
	SubmittedAt   time.Time `json:"submittedAt"`
	IsCurrent     bool      `json:"isCurrent"`
}

type Problem struct {
	Status        int
	Code, Message string
	Details       map[string]any
}

func (p *Problem) Error() string { return p.Code }
func problem(status int, code, msg string) *Problem {
	return &Problem{Status: status, Code: code, Message: msg}
}

var forbidden = problem(403, "FORBIDDEN", "仅本课学生可操作自己的提交")
var late = problem(409, "DEADLINE_PASSED", "作业已截止")
var invalid = problem(400, "VALIDATION_FAILED", "请检查文件、请求键和版本号")

type Service struct {
	db    *pgxpool.Pool
	store *storage.Store
	repo  *storage.Postgres
}

func New(db *pgxpool.Pool, store *storage.Store) *Service {
	return &Service{db, store, storage.NewPostgres(db)}
}

type queryer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}
type rule struct {
	assignment, course, member, requirement int64
	deadline                                time.Time
	replace                                 bool
	limits                                  storage.Limits
}

// A replacement or history read resolves the assignment from the submission.
// Never trust a caller-supplied course or author ID.
func authorize(ctx context.Context, q queryer, account, aid, sid int64, lock bool) (rule, error) {
	var r rule
	var author int64
	if sid != 0 {
		err := q.QueryRow(ctx, "SELECT assignment_id,author_member_id FROM submission_records WHERE id=$1", sid).Scan(&aid, &author)
		if errors.Is(err, pgx.ErrNoRows) {
			return r, problem(404, "SUBMISSION_NOT_FOUND", "未找到提交记录")
		}
		if err != nil {
			return r, err
		}
	}
	query := `SELECT a.id,a.course_id,v.id,v.deadline,a.allow_replacement,v.max_size_bytes,
 ARRAY(SELECT extension FROM requirement_formats WHERE requirement_version_id=v.id)
 FROM assignments a JOIN assignment_requirement_versions v ON v.id=a.current_requirement_version_id WHERE a.id=$1`
	// Lock before reading the current pointer in a fresh READ COMMITTED snapshot.
	if lock {
		if _, err := q.Exec(ctx, "SELECT id FROM assignments WHERE id=$1 FOR UPDATE", aid); err != nil {
			return r, err
		}
	}
	err := q.QueryRow(ctx, query, aid).Scan(&r.assignment, &r.course, &r.requirement, &r.deadline, &r.replace, &r.limits.MaxBytes, &r.limits.AllowedExtensions)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, problem(404, "ASSIGNMENT_NOT_FOUND", "未找到已发布的作业")
	}
	if err != nil {
		return r, err
	}
	query = `SELECT m.id FROM course_members m JOIN accounts u ON u.id=m.account_id
 WHERE m.course_id=$1 AND u.id=$2 AND m.active AND u.active AND u.activation_state='active' AND m.role='student'`
	if lock {
		query += " FOR SHARE OF m,u"
	}
	err = q.QueryRow(ctx, query, r.course, account).Scan(&r.member)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && sid != 0 && author != r.member {
		return r, forbidden
	}
	return r, err
}

// Previously accepted uploads may need replay after a stricter revision.
func (s *Service) UploadLimit(ctx context.Context, account, aid, sid int64) (int64, error) {
	return s.preflight(ctx, account, aid, sid, "")
}

// Newly keyed writes after the deadline must not touch the private volume.
// An acknowledged request can still be retried with its original file.
func (s *Service) preflight(ctx context.Context, account, aid, sid int64, key string) (int64, error) {
	r, err := authorize(ctx, s.db, account, aid, sid, false)
	if err != nil {
		return 0, err
	}
	var maxBytes int64
	var expired, sealed, prior bool
	err = s.db.QueryRow(ctx, `SELECT greatest($1::bigint, coalesce(max(w.file_size),0)), clock_timestamp()>=$4::timestamptz,
 coalesce(bool_or(sr.sealed_version_id IS NOT NULL),false),
 EXISTS(SELECT 1 FROM idempotency_records WHERE account_id=$5 AND method='POST' AND resource=$6 AND request_key=$7)
 FROM submission_records sr JOIN work_versions w ON w.submission_record_id=sr.id
 WHERE sr.assignment_id=$2 AND sr.author_member_id=$3`, r.limits.MaxBytes, r.assignment, r.member, r.deadline, account, resourcePath(aid, sid), key).Scan(&maxBytes, &expired, &sealed, &prior)
	if err != nil {
		return 0, err
	}
	if key != "" && !prior && expired {
		if sealed {
			return 0, problem(409, "ASSIGNMENT_SEALED", "作业已封存")
		}
		return 0, late
	}
	return maxBytes, nil
}

func resourcePath(aid, sid int64) string {
	if sid != 0 {
		return fmt.Sprintf("/api/submissions/%d/versions", sid)
	}
	return fmt.Sprintf("/api/assignments/%d/submissions", aid)
}

func (s *Service) Submit(ctx context.Context, account, aid int64, key, name string, file io.Reader) (Receipt, error) {
	if aid <= 0 {
		return Receipt{}, invalid
	}
	return s.save(ctx, account, aid, 0, 0, key, name, file)
}
func (s *Service) Replace(ctx context.Context, account, sid int64, base int, key, name string, file io.Reader) (Receipt, error) {
	if sid <= 0 || base <= 0 {
		return Receipt{}, invalid
	}
	return s.save(ctx, account, 0, sid, base, key, name, file)
}

func fingerprint(name, digest string, base int) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s", base, digest, name))))
}

func (s *Service) save(ctx context.Context, account, aid, sid int64, base int, key, name string, file io.Reader) (Receipt, error) {
	var out Receipt
	if strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > 64 || strings.TrimSpace(name) == "" || strings.ContainsAny(name+key, "\x00\r\n") || strings.ContainsAny(name, "/\\") || !utf8.ValidString(name+key) || file == nil {
		return out, invalid
	}
	limit, err := s.preflight(ctx, account, aid, sid, key)
	if err != nil {
		return out, err
	}
	saved, err := s.repo.Save(ctx, s.store, name, file, storage.Limits{MaxBytes: limit, AllowedExtensions: []string{"txt", "pdf"}})
	if err != nil {
		status, code := storage.UploadError(err)
		if status >= 500 {
			return out, err
		}
		return out, problem(status, code, map[int]string{400: "文件为空或无效", 413: "文件超过大小限制", 415: "文件格式或内容不符合要求"}[status])
	}
	resource := resourcePath(aid, sid)
	digest := fingerprint(name, saved.Digest, base)
	replay := false
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := authorize(ctx, tx, account, aid, sid, true)
		if err != nil {
			return err
		}
		var original string
		var body []byte
		err = tx.QueryRow(ctx, `SELECT request_digest,response_body FROM idempotency_records
 WHERE account_id=$1 AND method='POST' AND resource=$2 AND request_key=$3`, account, resource, key).Scan(&original, &body)
		if err == nil {
			if original != digest {
				return problem(409, "IDEMPOTENCY_KEY_REUSED", "同一请求键已用于其他提交内容")
			}
			replay = true
			if err := json.Unmarshal(body, &out); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "SELECT work_version_id FROM submission_receipts WHERE id=$1", out.ReceiptID).Scan(&out.WorkVersionID)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
		if saved.Bytes > r.limits.MaxBytes {
			return problem(413, "FILE_TOO_LARGE", "文件超过作业大小限制")
		}
		if !slices.Contains(r.limits.AllowedExtensions, ext) {
			return problem(415, "UNSUPPORTED_FILE_TYPE", "文件格式不符合作业要求")
		}
		out = Receipt{AssignmentID: r.assignment, FileName: name, FileSize: saved.Bytes, Status: "submitted"}
		if err = appendWork(ctx, tx, r, sid, base, resource+":"+key, ext, saved.Key, &out); err != nil {
			return err
		}
		body, err = json.Marshal(out)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO idempotency_records(account_id,method,resource,request_key,request_digest,response_status,response_body)
 VALUES($1,'POST',$2,$3,$4,201,$5)`, account, resource, key, digest, body)
		return err
	})
	if replay || err != nil {
		// The guard checks committed references, including after an uncertain COMMIT.
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = s.store.Discard(cleanup, saved.Key, s.repo)
	}
	if err != nil {
		return Receipt{}, err
	}
	return out, nil
}
