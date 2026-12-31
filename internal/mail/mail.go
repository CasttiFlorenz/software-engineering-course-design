// Package mail 实现 Resend 邮件适配器。密钥只在服务端构造请求头，不进入日志与前端。
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.resend.com"

// Resend 通过 HTTPS 调用 Resend 的 POST /emails。
type Resend struct {
	APIKey  string
	From    string
	BaseURL string
	Client  *http.Client
}

func NewResend(apiKey, from, baseURL string) *Resend {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}
	return &Resend{
		APIKey:  strings.TrimSpace(apiKey),
		From:    strings.TrimSpace(from),
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// SendVerification 投递一次性验证码。返回 nil 仅表示服务已受理，不代表已送达收件箱。
func (r *Resend) SendVerification(ctx context.Context, key, to, code string, expiresAt time.Time) error {
	if r == nil || r.APIKey == "" || r.From == "" {
		return errors.New("邮件服务未配置")
	}
	body, err := json.Marshal(map[string]any{
		"from":    r.From,
		"to":      []string{to},
		"subject": "研改 - 邮箱验证码",
		"text": fmt.Sprintf("你的验证码是 %s，%s 前有效。验证码仅供本人完成激活、改密或找回密码使用，请勿转发。",
			code, expiresAt.UTC().Format("2006-01-02 15:04 UTC")),
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.BaseURL+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+r.APIKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", key)

	response, err := r.Client.Do(request)
	if err != nil {
		return fmt.Errorf("发送验证码邮件失败: %w", err)
	}
	defer response.Body.Close()
	// 只读取少量响应用于排错，避免把供应商响应写入日志或错误信息。
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("邮件服务返回 %d", response.StatusCode)
	}
	return nil
}
