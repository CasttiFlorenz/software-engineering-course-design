package submission

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDeadline(t *testing.T) {
	r := rule{deadline: time.Unix(1800000000, 0)}
	for _, delta := range []time.Duration{-time.Microsecond, 0, time.Microsecond} {
		err := r.checkDeadline(r.deadline.Add(delta))
		if (delta < 0 && err != nil) || (delta >= 0 && err != late) {
			t.Errorf("offset %s: %v", delta, err)
		}
	}
}

func TestFingerprint(t *testing.T) {
	first := fingerprint("答案.txt", "123", 1)
	if first != fingerprint("答案.txt", "123", 1) {
		t.Fatal("identical requests should replay")
	}
	for _, other := range []string{fingerprint("其他.txt", "123", 1), fingerprint("答案.txt", "124", 1), fingerprint("答案.txt", "123", 2)} {
		if other == first {
			t.Fatal("name, content and base version must all participate in idempotency")
		}
	}
}

func TestPublicReceipt(t *testing.T) {
	n := 2
	for _, value := range []any{
		Receipt{ReceiptID: 10, WorkVersionID: 321, VersionNo: n, SealedVersionNo: &n, Status: "sealed"},
		Version{ReceiptID: 10, WorkVersionID: 321, VersionNo: n, IsCurrent: true},
	} {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err = json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		if fields["receiptId"] != float64(10) || fields["versionNo"] != float64(n) || strings.Contains(string(b), "321") {
			t.Fatalf("unexpected public fields: %s", b)
		}
	}
}

func TestRejectInvalidUploadBeforeStorage(t *testing.T) {
	s := new(Service)
	for _, tc := range []struct{ key, name string }{{" ", "work.pdf"}, {strings.Repeat("a", 65), "work.txt"}, {"a", "../work.pdf"}, {"a", "sub\\work.txt"}, {"a", "a\x00.txt"}, {"a", " "}} {
		_, err := s.Submit(t.Context(), 1, 2, tc.key, tc.name, strings.NewReader("text"))
		if !errors.Is(err, invalid) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	}
	if _, err := s.Replace(t.Context(), 1, 2, 0, "k", "work.txt", strings.NewReader("text")); !errors.Is(err, invalid) {
		t.Fatal("missing base version")
	}
}
