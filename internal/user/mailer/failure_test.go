package mailer

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	"github.com/wneessen/go-mail"
)

// 地址或配置不对、还没去连服务器就停下的: 说得出停在哪一步, 说不出收件地址。
func TestSMTPMailer_没开始投递的说在哪一步(t *testing.T) {
	const broken = "someone@@example.test"
	if err := mail.NewMsg().To(broken); err == nil || !strings.Contains(err.Error(), "someone@") {
		t.Fatalf("对照不成立: 发信库的原文里没有收件地址: %v", err)
	}
	good := SMTPConfig{Host: "smtp.example.test", Port: 587, From: "Geass <noreply@example.test>"}
	noPort := good
	noPort.Port = 0
	for name, tc := range map[string]struct {
		cfg  SMTPConfig
		to   string
		want []string
	}{
		"收件地址不对": {good, broken, []string{"设置收件人"}},
		"没有端口":   {noPort, "someone@example.test", []string{"装配 SMTP 客户端", mail.ErrInvalidPort.Error()}},
	} {
		err := NewSMTPMailer(tc.cfg).SendMessage(context.Background(), messages.Message{To: tc.to, Purpose: messages.PurposeRegister, Locale: "ja"})
		if err == nil || reasonOf(err) != FailureOther {
			t.Fatalf("%s: 应是「其它」, 得到 %v", name, err)
		}
		for _, want := range append(tc.want, "reason=other", "letter=code:register", "locale=ja") {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: 没有 %q: %s", name, want, err)
			}
		}
		if strings.Contains(err.Error(), "someone") {
			t.Errorf("%s: 带着收件地址: %s", name, err)
		}
	}
}

// 线索只取自类型与固定的字段: 一层层包着的、并在一起的都看得到, 文字里的地址带不出来。
func TestCluesOf(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	for name, tc := range map[string]struct {
		err  error
		want []string
	}{
		"连不上":     {fmt.Errorf("to someone@example.test: %w", refused), []string{"net dial", "connection refused"}},
		"解析不到地址":  {&net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "smtp.example.test"}}, []string{"net dial", "dns lookup", "*net.DNSError"}},
		"证书不认":    {fmt.Errorf("starttls: %w", x509.UnknownAuthorityError{}), []string{"x509.UnknownAuthorityError"}},
		"并在一起的":   {errors.Join(errors.New("someone@example.test"), fmt.Errorf("close: %w", io.EOF)), []string{"*errors.errorString", "EOF"}},
		"同样的只说一次": {errors.Join(refused, refused), []string{"net dial", "connection refused"}},
	} {
		if got := cluesOf(tc.err); !slices.Equal(got, tc.want) {
			t.Errorf("%s: 得到 %q, 应是 %q", name, got, tc.want)
		}
	}
}
