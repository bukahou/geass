package internal

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/bukahou/geass/internal/user/mailer"
)

// smtpInbox 一个真的收信服务器 (要 STARTTLS 与登录, 与线上的发信服务同一套握手): 测试里的信都经 SMTP 往返一次。
type smtpInbox struct {
	t        *testing.T
	listener net.Listener
	tls      *tls.Config
	client   *tls.Config

	mu       sync.Mutex
	received []receivedMail
	arrived  chan struct{}
	trouble  smtpTrouble
}

// smtpTrouble 让收信服务器出哪一种毛病。
type smtpTrouble string

const (
	troubleRefuse smtpTrouble = "refuse" // 收件时一律拒绝, 回答里带着收件地址 (线上的发信服务就是这样)
	troubleAuth   smtpTrouble = "auth"   // 登录不通过
	troubleHang   smtpTrouble = "hang"   // 连得上, 不说话
	troubleStall  smtpTrouble = "stall"  // 登录之后不再说话
	troubleDrop   smtpTrouble = "drop"   // 登录之后断开
	troubleQuit   smtpTrouble = "quit"   // 信收下了, 告别时断开
)

func (s *smtpInbox) makeTrouble(t smtpTrouble) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trouble = t
}

func (s *smtpInbox) has(t smtpTrouble) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trouble == t
}

// receivedMail 收到的一封信 (主题与两份正文已解码)。
type receivedMail struct {
	To, From, Subject, Text, HTML, Language string
}

var sixDigits = regexp.MustCompile(`(?m)^\s+(\d{6})\s*$`)

// code 信里的 6 位验证码。
func (m receivedMail) code(t *testing.T) string {
	t.Helper()
	found := sixDigits.FindStringSubmatch(m.Text)
	if found == nil {
		t.Fatalf("信里没有验证码:\n%s", m.Text)
	}
	if !strings.Contains(m.HTML, ">"+found[1]+"<") {
		t.Errorf("HTML 那一份里没有同一个验证码")
	}
	return found[1]
}

var recoveryLinkToken = regexp.MustCompile(regexp.QuoteMeta(webOrigin) + `/recovery#token=([A-Za-z0-9_-]{32})(?:\s|$)`)

// link 信里链接带的串 (网页从 # 后面读到、提交时交回来的那一段)。
func (m receivedMail) link(t *testing.T) string {
	t.Helper()
	found := recoveryLinkToken.FindStringSubmatch(m.Text)
	if found == nil {
		t.Fatalf("信里没有链接:\n%s", m.Text)
	}
	if !strings.Contains(m.HTML, `href="`+webOrigin+`/recovery#token=`+found[1]+`"`) {
		t.Errorf("HTML 那一份的按钮不是同一个链接")
	}
	return found[1]
}

func newSMTPInbox(t *testing.T) *smtpInbox {
	t.Helper()
	certs := httptest.NewUnstartedServer(nil) // 只借它的自签证书 (认 127.0.0.1)
	certs.StartTLS()
	t.Cleanup(certs.Close)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	roots := x509.NewCertPool()
	roots.AddCert(certs.Certificate())
	inbox := &smtpInbox{
		t: t, listener: listener, arrived: make(chan struct{}, 1000),
		tls:    &tls.Config{Certificates: certs.TLS.Certificates},
		client: &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12},
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go inbox.serve(conn)
		}
	}()
	return inbox
}

func (s *smtpInbox) mailer() *mailer.SMTPMailer {
	host, port, _ := net.SplitHostPort(s.listener.Addr().String())
	n, _ := strconv.Atoi(port)
	return mailer.NewSMTPMailer(mailer.SMTPConfig{
		Host: host, Port: n, Username: "sender", Password: "smtp-password-for-tests", From: "Geass <noreply@example.test>", TLS: s.client, Timeout: time.Second,
	})
}

// rawFailure 不经过 SMTPMailer, 直接往这里寄一封, 发信库交回来的错误原文。
func (s *smtpInbox) rawFailure(to string) string {
	s.t.Helper()
	msg := gomail.NewMsg()
	if err := errors.Join(msg.From("noreply@example.test"), msg.To(to)); err != nil {
		s.t.Fatal(err)
	}
	address := s.listener.Addr().(*net.TCPAddr)
	client, err := gomail.NewClient(address.IP.String(), gomail.WithPort(address.Port), gomail.WithTLSConfig(s.client), gomail.WithTimeout(time.Second),
		gomail.WithSMTPAuth(gomail.SMTPAuthPlain), gomail.WithUsername("sender"), gomail.WithPassword("smtp-password-for-tests"))
	if err != nil {
		s.t.Fatal(err)
	}
	if err := client.DialAndSend(msg); err != nil {
		return err.Error()
	}
	return ""
}

func (s *smtpInbox) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	text := textproto.NewReader(bufio.NewReader(conn))
	reply := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
	secured, loggedIn := false, false
	var to string
	if s.has(troubleHang) {
		_, _ = text.ReadLine() // 等到对方放弃
		return
	}
	reply("220 inbox ESMTP")
	for {
		line, err := text.ReadLine()
		if err != nil {
			return
		}
		verb, _, _ := strings.Cut(strings.ToUpper(line), " ")
		switch {
		case verb == "EHLO" && !secured:
			reply("250-inbox")
			reply("250 STARTTLS")
		case verb == "EHLO":
			reply("250-inbox")
			reply("250 AUTH PLAIN")
		case verb == "STARTTLS":
			reply("220 go")
			upgraded := tls.Server(conn, s.tls)
			if upgraded.Handshake() != nil {
				return
			}
			conn, text, secured = upgraded, textproto.NewReader(bufio.NewReader(upgraded)), true
		case verb == "AUTH" && s.has(troubleAuth):
			reply("535 5.7.8 authentication credentials invalid")
		case verb == "MAIL" && s.has(troubleStall):
			_, _ = text.ReadLine()
			return
		case (verb == "MAIL" && s.has(troubleDrop)) || (verb == "QUIT" && s.has(troubleQuit)):
			return
		case verb == "AUTH" && secured:
			loggedIn = true
			reply("235 ok")
		case !loggedIn && (verb == "MAIL" || verb == "RCPT" || verb == "DATA"):
			reply("530 authentication required")
		case verb == "MAIL":
			reply("250 ok")
		case verb == "RCPT":
			to = strings.Trim(line[strings.Index(line, "<"):], "<> ")
			if s.has(troubleRefuse) {
				reply("550 5.1.1 <" + to + "> no such mailbox")
				continue
			}
			reply("250 ok")
		case verb == "DATA":
			reply("354 go")
			body, err := text.ReadDotBytes()
			if err != nil {
				return
			}
			s.store(to, body)
			reply("250 queued")
		case verb == "QUIT":
			reply("221 bye")
			return
		default: // NOOP、RSET
			reply("250 ok")
		}
	}
}

func (s *smtpInbox) store(to string, raw []byte) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		s.t.Errorf("收到的不是一封合法的信: %v", err)
		return
	}
	bodies, err := readBodies(msg)
	if err != nil {
		s.t.Errorf("信的正文解不开: %v", err)
		return
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		s.t.Errorf("信的主题解不开: %v", err)
	}
	s.mu.Lock()
	s.received = append(s.received, receivedMail{
		To: to, From: msg.Header.Get("From"), Subject: subject, Language: msg.Header.Get("Content-Language"),
		Text: bodies["text/plain"], HTML: bodies["text/html"],
	})
	s.mu.Unlock()
	s.arrived <- struct{}{}
}

// readBodies 信的每一份正文, 按类型。都要是 UTF-8 的「两份任选其一」, 不带附件。
func readBodies(msg *mail.Message) (map[string]string, error) {
	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	if kind != "multipart/alternative" {
		return nil, fmt.Errorf("应是 multipart/alternative, 实际 %s", kind)
	}
	bodies := map[string]string{}
	for parts := multipart.NewReader(msg.Body, params["boundary"]); ; {
		part, err := parts.NextPart() // quoted-printable 它自己解
		if errors.Is(err, io.EOF) {
			return bodies, nil
		}
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		kind, params, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil || !strings.EqualFold(params["charset"], "utf-8") {
			return nil, fmt.Errorf("正文的类型不对: %s (%v)", part.Header.Get("Content-Type"), err)
		}
		bodies[kind] = strings.ReplaceAll(string(content), "\r\n", "\n")
	}
}

// next 等下一封信 (按到的先后取走)。
func (s *smtpInbox) next() receivedMail {
	s.t.Helper()
	select {
	case <-s.arrived:
	case <-time.After(10 * time.Second):
		s.t.Fatal("10 秒内没有收到信")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.received[0]
	s.received = s.received[1:]
	return m
}

// count 收到、还没取走的信有几封。
func (s *smtpInbox) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.received)
}

// empty 断言没有别的信 (先等在途的发完)。
func (s *smtpInbox) empty(drain func()) {
	s.t.Helper()
	drain()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.received) != 0 {
		s.t.Errorf("不该有信, 却收到了: %+v", s.received)
	}
}
