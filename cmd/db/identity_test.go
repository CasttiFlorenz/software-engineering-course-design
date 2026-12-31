package main

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

// Exercise the storage contract. The HTTP handlers own authentication, authorization
// and the policy for issuing and consuming verification requests.
func testIdentity(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	reject(t, db, "23514", "UPDATE accounts SET name=' ' WHERE login='A'")
	reject(t, db, "23514", "UPDATE accounts SET email='pending@example.invalid' WHERE login='A'")
	reject(t, db, "23514", "UPDATE accounts SET email_verified_at=now() WHERE login='A'")
	reject(t, db, "23503", `INSERT INTO sessions(token_hash,account_id,restricted,expires_at)
        VALUES (sha256('orphan'),-1,true,now())`)
	_, err := db.Exec(ctx, `
        INSERT INTO sessions(token_hash,account_id,restricted,expires_at)
        SELECT sha256(convert_to(label,'UTF8')),id,true,now()+interval '1 hour'
        FROM accounts CROSS JOIN (VALUES ('first'),('second')) AS logins(label) WHERE login='B';
        UPDATE accounts SET must_change=false WHERE login='B';
        UPDATE sessions SET revoked_at=now() WHERE account_id=(SELECT id FROM accounts WHERE login='B');
        INSERT INTO sessions(token_hash,account_id,restricted,expires_at)
        SELECT sha256('third'),id,false,now()+interval '1 hour' FROM accounts WHERE login='B'`)
	must(t, err)
	check(t, db, `SELECT count(*) FILTER (WHERE s.restricted AND s.revoked_at IS NOT NULL)=2
        AND count(*) FILTER (WHERE NOT s.restricted AND NOT a.must_change AND s.revoked_at IS NULL)=1
        FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE a.login='B'`)
	reject(t, db, "23505", "INSERT INTO sessions SELECT * FROM sessions LIMIT 1")

	const request = `INSERT INTO email_verifications(account_id,target_email,code_hash,created_at,expires_at)
        SELECT id,'new@example.invalid',sha256('fixture'),'2026-01-01 00:00Z','2026-01-01 00:10Z'
        FROM accounts WHERE login='B'`
	_, err = db.Exec(ctx, request)
	must(t, err)
	check(t, db, "SELECT failed_attempts=0 AND accepted_at IS NULL FROM email_verifications")
	reject(t, db, "23505", request)
	reject(t, db, "23514", "UPDATE email_verifications SET expires_at=created_at")
	reject(t, db, "23514", "UPDATE email_verifications SET failed_attempts=-1")
	reject(t, db, "23514", "UPDATE email_verifications SET consumed_at=created_at")
	reject(t, db, "23514", "UPDATE email_verifications SET accepted_at=expires_at")
	_, err = db.Exec(ctx, `UPDATE email_verifications SET failed_attempts=1,
        invalidated_at=created_at+interval '1 minute'`)
	must(t, err)
	_, err = db.Exec(ctx, request)
	must(t, err)
	_, err = db.Exec(ctx, "UPDATE email_verifications SET accepted_at=created_at WHERE invalidated_at IS NULL")
	must(t, err)
	reject(t, db, "23514", "UPDATE email_verifications SET consumed_at=expires_at WHERE accepted_at IS NOT NULL")
	reject(t, db, "23514", "UPDATE email_verifications SET consumed_at=created_at, invalidated_at=created_at WHERE accepted_at IS NOT NULL")
	check(t, db, "SELECT email IS NULL FROM accounts WHERE login='B'")
	// A failed address update must leave the request available for a retry.
	const consume = `WITH confirmed AS (
            UPDATE email_verifications SET consumed_at=accepted_at+interval '1 second'
            WHERE accepted_at IS NOT NULL AND invalidated_at IS NULL AND consumed_at IS NULL
            RETURNING account_id,target_email,consumed_at
        ) UPDATE accounts a SET email=c.target_email`
	const match = " FROM confirmed c WHERE a.id=c.account_id"
	reject(t, db, "23514", consume+match)
	check(t, db, "SELECT NOT EXISTS (SELECT FROM email_verifications WHERE consumed_at IS NOT NULL)")
	for _, expected := range []int64{1, 0} {
		result, err := db.Exec(ctx, consume+", email_verified_at=c.consumed_at, activation_state='active'"+match)
		must(t, err)
		if result.RowsAffected() != expected {
			t.Fatal("unexpected number of verified addresses")
		}
	}
	check(t, db, `SELECT email='new@example.invalid' AND email_verified_at IS NOT NULL
        FROM accounts WHERE login='B'`)
}

func testMembershipHistory(t *testing.T, db *pgx.Conn) {
	t.Helper()
	_, err := db.Exec(t.Context(), `
        INSERT INTO course_members(course_id,account_id,role)
        SELECT c.id,a.id,'student' FROM courses c CROSS JOIN accounts a
        WHERE a.login='A' AND c.code='M1-X';
        UPDATE course_members SET active=false WHERE account_id=(SELECT id FROM accounts WHERE login='A')
        AND course_id=(SELECT id FROM courses WHERE code='M1')`)
	must(t, err)
	reject(t, db, "23503", "UPDATE course_members SET account_id=-1 WHERE NOT active AND role='student'")
	reject(t, db, "23503", "DELETE FROM course_members WHERE NOT active AND role='student'")
	check(t, db, `SELECT count(*)=2 AND bool_and(m.active=(c.code='M1-X'))
        FROM accounts a JOIN course_members m ON m.account_id=a.id JOIN courses c ON c.id=m.course_id
        WHERE a.login='A'`)
}
