package letters

import (
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var japanese = language{
	tag:       "ja",
	font:      "-apple-system,BlinkMacSystemFont,'Hiragino Sans','Noto Sans CJK JP','Yu Gothic',Meiryo,Arial,sans-serif",
	codeLabel: "確認コード", setupCodeLabel: "設定コード", identifierLabel: "ログイン名", newAddressLabel: "新しいアドレス",
	validFor: func(d time.Duration) string {
		if hours, whole := wholeHours(d); whole {
			return fmt.Sprintf("%d 時間有効", hours)
		}
		return fmt.Sprintf("%d 分間有効", int(d/time.Minute))
	},
	once:      "一度だけ使えます",
	automatic: "このメールは Geass から自動で送信しています。返信は届きません。", openSite: "Geass を開く",
	contactNow: "すぐに管理者{contact}にご連絡ください。", contactOpen: "（", contactClose: "）",

	letters: map[letterKind]wording{
		code(messages.PurposeRegister): {
			Subject: "登録の確認コード", Heading: [2]string{"あと一歩です。", "メールの確認を"},
			Lead: "登録画面でこの確認コードを入力し、パスワードを決めると、アカウントができます。",
			Foot: "お心当たりがなければ、このメールは無視してください。コードがなければアカウントは作られません。",
		},
		code(messages.PurposeRecoverPassword): {
			Subject: "パスワードの再設定", Heading: [2]string{"新しいパスワードを", "決めましょう"},
			Lead:            "ボタンから、そのまま新しいパスワードを設定できます。",
			LeadWithoutLink: "再設定を申し込んだ画面でこの確認コードを入力すると、新しいパスワードを設定できます。",
			Button:          "新しいパスワードを設定",
			WithoutButton:   "ボタンが開けないときは、再設定を申し込んだ画面でこの確認コードを入力してください。",
			Foot:            "お心当たりがなければ、このメールは無視してください。パスワードは変わりません。",
		},
		code(messages.PurposeChangeEmail): {
			Subject: "新しいメールアドレスの確認", Heading: [2]string{"新しいアドレスの", "確認です"},
			Lead: "「アカウントとセキュリティ」でこの確認コードを入力すると、これからはこのアドレスでログインし、お知らせもここに届きます。",
			Foot: "お心当たりがなければ、このメールは無視してください。コードがなければ変更されません。",
		},
		code(PurposePasswordChange): {
			Subject: "パスワード変更の確認コード", Heading: [2]string{"ご本人の", "確認です"},
			Lead: "「アカウントとセキュリティ」でこの確認コードを入力し、新しいパスワードを決めてください。",
			Foot: "お心当たりがない場合、ほかの人があなたのアカウントにログインしています。「ログイン中の端末」で心当たりのない端末をログアウトし、パスワードを変更してください。",
		},
		code(messages.PurposeSetupPassword): {
			Subject: "パスワードを設定してください", Heading: [2]string{"アカウントの", "パスワードを設定"},
			Lead:   "管理者から設定コードが届いています。設定画面でログイン名と設定コードを入力し、パスワードを決めてください。",
			Button: "設定画面を開く",
			Foot:   "このメールに心当たりがなければ、管理者{contact}にご連絡ください。",
		},

		notice(messages.NoticeExistingAccount): {
			Subject: "このアドレスで登録がありました", Heading: [2]string{"このアドレスには", "もうアカウントがあります"},
			Lead:   "このアドレスで登録しようとした人がいます。新しいアカウントは作られず、今のアカウントもそのままです。",
			Button: "ログイン", More: "パスワードを忘れた",
			Foot: "お心当たりがなければ、このメールは無視してください。",
		},
		notice(messages.NoticeEmailChanged): {
			Subject: "メールアドレスが変更されました", Heading: [2]string{"メールアドレスを", "変更しました"},
			Lead: "これからのお知らせは新しいアドレスに届きます。このアドレスではログインできなくなりました。",
			Foot: "お心当たりがなければ、すぐに管理者{contact}にご連絡ください。",
		},
		notice(messages.NoticePasswordChanged): {
			Subject: "パスワードが変更されました", Heading: [2]string{"パスワードを", "変更しました"},
			Lead:  "すべての端末からログアウトしました。新しいパスワードでログインし直してください。",
			Alert: "お心当たりがない場合は、", Button: "すぐに再設定する",
		},
		notice(messages.NoticePasswordSet): {
			Subject: "パスワードが設定されました", Heading: [2]string{"パスワードを", "設定しました"},
			Lead:  "これからはログイン名とこのパスワードでログインできます。",
			Alert: "お心当たりがない場合は、", Button: "すぐに再設定する",
		},
		notice(messages.NoticeRecoveryCompleted): {
			Subject: "パスワードが再設定されました", Heading: [2]string{"新しいパスワードに", "なりました"},
			Lead:  "「パスワードを忘れた」から再設定されました。それまでログインしていた端末はすべてログアウトしました。",
			Alert: "お心当たりがない場合は、", Button: "すぐに再設定する",
		},
		notice(messages.NoticeSetupIssued): {
			Subject: "管理者がパスワードの再設定を始めました", Heading: [2]string{"パスワードの再設定が", "始まりました"},
			Lead: "管理者による再設定です。別にお届けする設定コードで、新しいパスワードを決めてください。",
			Foot: "頼んだ覚えがなければ、すぐに管理者{contact}にご連絡ください。",
		},
	},
}
