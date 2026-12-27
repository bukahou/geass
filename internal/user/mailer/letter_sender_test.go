package mailer

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/user/letters"
)

type captured struct{ messages.Message }

func (c *captured) SendMessage(_ context.Context, m messages.Message) error {
	c.Message = m
	return nil
}

// 投递的是换过文字的那一封; 本站没写的种类照样寄, 用内核给的文字。
func TestLetterSender(t *testing.T) {
	var got captured
	sender := NewLetterSender(&got, letters.NewComposer(letters.Options{}))
	kernel := messages.Message{To: "someone@example.test", Locale: "en", Purpose: messages.PurposeRegister, Code: "482913", ValidFor: 10 * time.Minute, Subject: "kernel", Text: "kernel"}
	if err := sender.SendMessage(context.Background(), kernel); err != nil || got.Subject != "Your sign-up code" || got.HTML == "" || got.To != kernel.To {
		t.Errorf("没换上本站的文字: %v %+v", err, got.Message)
	}
	kernel.Purpose = messages.PurposeConfirmIdentity
	if err := sender.SendMessage(context.Background(), kernel); err != nil || got.Message != kernel {
		t.Errorf("本站没写的种类应原样寄: %v %+v", err, got.Message)
	}
}
