package letters

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// 只有改密码时才换; 找回自己的信、改密码途中别的信都不动。换过的那封不带链接: 带着的话, 点开就是找回页。
func TestActual(t *testing.T) {
	changing := ForPasswordChange(context.Background())
	recovery := messages.Message{Purpose: messages.PurposeRecoverPassword, Code: "482913", Link: site + "/recovery#token=" + linkSecret, LinkValidFor: time.Hour, To: "a@example.test"}
	want := recovery
	want.Purpose, want.Link, want.LinkValidFor = PurposePasswordChange, "", 0
	for name, tc := range map[string]struct {
		ctx       context.Context
		got, want messages.Message
	}{
		"找回":       {context.Background(), recovery, recovery},
		"改密码":      {changing, recovery, want},
		"找回完成":     {context.Background(), messages.Message{Notice: messages.NoticeRecoveryCompleted}, messages.Message{Notice: messages.NoticeRecoveryCompleted}},
		"改密码完成":    {changing, messages.Message{Notice: messages.NoticeRecoveryCompleted, Purpose: messages.PurposeRecoverPassword}, messages.Message{Notice: messages.NoticePasswordChanged, Purpose: messages.PurposeRecoverPassword}},
		"改密码途中别的信": {changing, messages.Message{Purpose: messages.PurposeChangeEmail}, messages.Message{Purpose: messages.PurposeChangeEmail}},
	} {
		if got := Actual(tc.ctx, tc.got); got != tc.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for locale := range languages {
		letter := compose(t, Options{SiteURL: site}, rendered(t, messages.Message{Purpose: PurposePasswordChange}, locale))
		if strings.Contains(letter.Text+letter.HTML, "/recovery") || strings.Contains(letter.Text+letter.HTML, linkSecret) {
			t.Errorf("%s: 信里有找回的链接", locale)
		}
	}
}
