package identity

import (
	"errors"
	"strings"
	"testing"
)

func TestReadRoster(t *testing.T) {
	rows, err := readRoster([]byte("\ufefflogin,name\r\n0007,学生甲\r\n\r\n0007,同号\r\n0008,\r\n0009,姓名,额外列\r\n"))
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	if rows[0].input.Login != "0007" || rows[0].RowNo != 2 || rows[0].Reason != "" {
		t.Fatalf("leading zero or line number lost: %+v", rows[0])
	}
	if rows[1].RowNo != 4 || rows[1].Reason != "DUPLICATE_ROW" || rows[2].Reason != "MISSING_FIELD" || rows[3].Reason != "INVALID_ROW" {
		t.Fatalf("unexpected row validation: %+v", rows)
	}
	for _, data := range []string{"name,login\n甲,1", "login,name\n1,甲\n2,\"不完整", "login,name\n1,\xff", "login,name\n" + strings.Repeat("1,甲\n", MaxRosterRows+1)} {
		if _, err := readRoster([]byte(data)); !errors.Is(err, ErrMemberInput) {
			t.Fatal("expected whole file rejection")
		}
	}
}
