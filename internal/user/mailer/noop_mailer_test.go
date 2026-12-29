package mailer

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var secretMessage = messages.Message{
	To: "someone@example.test", Locale: "ja", Purpose: "recover_password",
	Subject: "482913 が確認コードです", Text: "コード: 482913\nhttps://example.test/recover?token=long-secret", HTML: "<b>482913</b>",
}

// 不发信的环境: 留一条「有这么一封信」, 而验证码、链接、主题、收件人都不进日志。
func TestNoopMailer_日志里没有验证码(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	if err := NewNoopMailer().SendMessage(context.Background(), secretMessage); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"kind":"code:recover_password"`) {
		t.Errorf("看不出是哪一种信: %s", logs.String())
	}
	for _, secret := range []string{"482913", "long-secret", "someone@", "確認コード"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("日志里有 %q: %s", secret, logs.String())
		}
	}
}

// 发不出去时的错误会进日志: 里面没有正文与验证码。
func TestSMTPMailer_错误里没有正文(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := NewSMTPMailer(SMTPConfig{Host: "127.0.0.1", Port: 1, Username: "u", Password: "smtp-secret", From: "Geass <noreply@example.test>"}).SendMessage(ctx, secretMessage)
	if err == nil {
		t.Fatal("应发不出去")
	}
	for _, secret := range []string{"482913", "long-secret", "smtp-secret", "確認コード"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("错误里有 %q: %v", secret, err)
		}
	}
}
