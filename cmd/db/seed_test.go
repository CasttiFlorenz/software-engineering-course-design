package main

import "testing"

func TestValidateRoster(t *testing.T) {
	tests := []struct {
		name   string
		logins []string
		want   string
	}{
		{"leading zero", []string{"001", "1"}, ""},
		{"duplicate", []string{"001", "001"}, "第 2 行与第 1 行账号重复"},
		{"missing", []string{"001", ""}, "第 2 行缺少账号"},
		{"blank", []string{" \t"}, "第 1 行缺少账号"},
		{"extra space", []string{" 001"}, "第 1 行账号首尾有空白"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rows := make([]member, len(tc.logins))
			for i, login := range tc.logins {
				rows[i].login = login
				rows[i].name = "测试成员"
			}
			var got string
			if err := validateRoster(rows); err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMissingName(t *testing.T) {
	err := validateRoster([]member{{login: "001", name: " \t"}})
	if err == nil || err.Error() != "第 1 行缺少姓名" {
		t.Fatalf("expected row-specific missing name error, got %v", err)
	}
}
