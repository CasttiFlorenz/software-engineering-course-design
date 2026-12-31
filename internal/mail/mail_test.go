package mail

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSendVerification 校验 Resend 请求形状与失败处理，测试中不记录验证码。
func TestSendVerification(t *testing.T) {
	var received struct {
		From, Subject, Text string
		To                  []string
		Auth, Key, Path     string
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Path = r.URL.Path
		received.Auth = r.Header.Get("Authorization")
		received.Key = r.Header.Get("Idempotency-Key")
		var body struct {
			From    string   `json:"from"`
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			Text    string   `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		received.From, received.To, received.Subject, received.Text = body.From, body.To, body.Subject, body.Text
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"id":"mock"}`))
	}))
	defer server.Close()

	sender := NewResend("test-key", "no-reply@example.com", server.URL)
	expires := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	if err := sender.SendVerification(context.Background(), "email-verification/7", "student@example.com", "012345", expires); err != nil {
		t.Fatal(err)
	}
	if received.Path != "/emails" || received.Auth != "Bearer test-key" || received.Key != "email-verification/7" {
		t.Fatalf("unexpected request: %+v", received)
	}
	if received.From != "no-reply@example.com" || len(received.To) != 1 || received.To[0] != "student@example.com" {
		t.Fatalf("unexpected envelope: %+v", received)
	}
	if received.Subject == "" || !strings.Contains(received.Text, "012345") || !strings.Contains(received.Text, "2026-12-29 12:00 UTC") {
		t.Fatalf("unexpected content: %+v", received)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer failing.Close()
	if err := NewResend("test-key", "no-reply@example.com", failing.URL).
		SendVerification(context.Background(), "email-verification/8", "a@example.com", "111111", expires); err == nil {
		t.Fatal("非 2xx 响应必须返回错误")
	}
}

// TestUnconfiguredSender 缺少密钥时不发出请求，直接失败。
func TestUnconfiguredSender(t *testing.T) {
	sender := NewResend("", "no-reply@example.com", "http://127.0.0.1:1")
	if sender.BaseURL != "http://127.0.0.1:1" {
		t.Fatalf("base url not kept: %s", sender.BaseURL)
	}
	start := time.Now()
	if err := sender.SendVerification(context.Background(), "k", "a@example.com", "123456", start); err == nil {
		t.Fatal("未配置密钥时必须失败")
	}
	if defaultSender := NewResend("k", "f", ""); defaultSender.BaseURL != defaultBaseURL {
		t.Fatalf("unexpected default base url: %s", defaultSender.BaseURL)
	}
}
