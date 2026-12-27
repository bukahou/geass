package mailer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/user/letters"
	"github.com/bukahou/geass/internal/user/model"
)

type failing struct{ err error }

func (f failing) SendMessage(context.Context, messages.Message) error { return f.err }

type memoryLog struct {
	rows []model.MailDelivery
	err  error
	live bool // 记的时候 ctx 还没到期
}

func (l *memoryLog) Insert(ctx context.Context, d *model.MailDelivery) error {
	l.rows, l.live = append(l.rows, *d), ctx.Err() == nil
	return l.err
}

// 投递的结果原样交回去: 记没记成、投递的 ctx 到没到期都不改它。没说原因的失败记成「其它」。
func TestRecordingSender(t *testing.T) {
	letter := messages.Message{To: "someone@example.test", Locale: "ja", Notice: messages.NoticePasswordChanged, Code: "482913"}
	for name, tc := range map[string]struct {
		sent   error
		record error
		want   string
	}{
		"寄出":        {nil, nil, ""},
		"寄出, 没记成":   {nil, errors.New("库连不上"), ""},
		"超时":        {fmt.Errorf("外面还包着一层: %w", &DeliveryError{Reason: FailureTimeout, Err: errors.New("to someone@example.test")}), nil, "timeout"},
		"没说原因, 没记成": {errors.New("初始化失败"), errors.New("库连不上"), "other"},
	} {
		log := &memoryLog{err: tc.record}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := NewRecordingSender(failing{tc.sent}, log).SendMessage(ctx, letter); !errors.Is(err, tc.sent) {
			t.Errorf("%s: 交回 %v", name, err)
		}
		if len(log.rows) != 1 || !log.live {
			t.Fatalf("%s: 记了 %d 行, ctx 可用 %v", name, len(log.rows), log.live)
		}
		row := log.rows[0]
		got := ""
		if row.Failure != nil {
			got = *row.Failure
		}
		if got != tc.want || row.Kind != "notice:password_changed" || row.Locale != "ja" || strings.Contains(fmt.Sprintf("%+v %s", row, got), "someone") {
			t.Errorf("%s: 记的是 %+v %q", name, row, got)
		}
	}
}

// 内核加了新的种类而这里没写名字时失败; 每种原因也要有说法。
func TestNames_一个不漏(t *testing.T) {
	kinds := []string{}
	for _, p := range append(messages.AllPurposes(), letters.PurposePasswordChange) {
		kinds = append(kinds, kindOf(messages.Message{Purpose: p}))
	}
	for _, n := range messages.AllNotices() {
		kinds = append(kinds, kindOf(messages.Message{Notice: n, Purpose: messages.PurposeRegister}))
	}
	seen := map[string]string{}
	for _, kind := range kinds {
		name := LetterName(kind)
		if other, taken := seen[name]; taken || name == LetterName("没有这种信") {
			t.Errorf("%s 没有自己的名字 (%q, 与 %s 相同)", kind, name, other)
		}
		seen[name] = kind
	}
	if len(letterNames) != len(kinds) {
		t.Errorf("名字有 %d 个, 种类有 %d 种", len(letterNames), len(kinds))
	}
	for _, reason := range AllFailureReasons() {
		if name, listed := reasonNames[reason]; !listed || name == "" || len(reason) > 16 { // 列宽 16
			t.Errorf("%s 没有说法, 或存不下", reason)
		}
	}
}
