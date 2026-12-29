package letters

import (
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var english = language{
	tag:       "en",
	font:      "-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif",
	codeLabel: "Code", setupCodeLabel: "Setup code", identifierLabel: "Sign-in name", newAddressLabel: "New address",
	validFor: func(d time.Duration) string {
		if hours, whole := wholeHours(d); whole {
			return "Valid for " + plural(hours, "hour")
		}
		return "Valid for " + plural(int(d/time.Minute), "minute")
	},
	once:      "Works once",
	automatic: "Geass sent this automatically. Replies aren't read.", openSite: "Open Geass",
	contactNow: "Contact the administrator{contact} right away.", contactOpen: " (", contactClose: ")",
	headingJoin: " ", sentenceJoin: " ",

	letters: map[letterKind]wording{
		code(messages.PurposeRegister): {
			Subject: "Your sign-up code", Heading: [2]string{"One more step:", "confirm your email"},
			Lead: "Enter this code on the sign-up page and choose a password. That's it.",
			Foot: "Not you? Ignore this email. No account is created without the code.",
		},
		code(messages.PurposeRecoverPassword): {
			Subject: "Reset your password", Heading: [2]string{"Choose a new", "password"},
			Lead:            "Use the button to set a new password right away.",
			LeadWithoutLink: "Enter this code on the page where you asked for the reset, then choose a new password.",
			Button:          "Set a new password",
			WithoutButton:   "If the button doesn't open, enter this code on the page where you asked for the reset:",
			Foot:            "Didn't ask for this? Ignore this email. Your password stays the same.",
		},
		code(messages.PurposeChangeEmail): {
			Subject: "Confirm your new email", Heading: [2]string{"Confirm this", "new address"},
			Lead: "Enter this code under Account & security. From then on you'll sign in and get mail at this address.",
			Foot: "Not you? Ignore this email. Nothing changes without the code.",
		},
		code(PurposePasswordChange): {
			Subject: "Your password change code", Heading: [2]string{"Confirm", "it's you"},
			Lead: "Enter this code in Account & security, then choose a new password.",
			Foot: "Not you? Someone else is signed in to your account. Go to Signed-in devices, sign out any you don't recognize, then change your password.",
		},
		code(messages.PurposeSetupPassword): {
			Subject: "Set your password", Heading: [2]string{"Set a password", "for your account"},
			Lead:   "The administrator sent you a setup code. Open the setup page, enter your sign-in name and the code, then choose a password.",
			Button: "Open the setup page",
			Foot:   "Weren't expecting this? Contact the administrator{contact}.",
		},

		notice(messages.NoticeExistingAccount): {
			Subject: "Someone tried to sign up with your email", Heading: [2]string{"This email already", "has an account"},
			Lead:   "Someone tried to sign up with this address. No new account was made, and yours hasn't changed.",
			Button: "Sign in", More: "Forgot password",
			Foot: "Not you? Ignore this email.",
		},
		notice(messages.NoticeEmailChanged): {
			Subject: "Your email was changed", Heading: [2]string{"Your email", "was changed"},
			Lead: "Mail now goes to the new address. This one no longer works for signing in.",
			Foot: "Not you? Contact the administrator{contact} right away.",
		},
		notice(messages.NoticePasswordChanged): {
			Subject: "Your password was changed", Heading: [2]string{"Your password", "was changed"},
			Lead:  "All your devices were signed out. Use the new password to sign in again.",
			Alert: "Wasn't you?", Button: "Reset it now",
		},
		notice(messages.NoticePasswordSet): {
			Subject: "Your password is set", Heading: [2]string{"Your password", "is set"},
			Lead:  "Sign in with your sign-in name and this password from now on.",
			Alert: "Wasn't you?", Button: "Reset it now",
		},
		notice(messages.NoticeRecoveryCompleted): {
			Subject: "Your password was reset", Heading: [2]string{"Your new password", "is in effect"},
			Lead:  "It was just reset through Forgot password. Devices that were signed in have been signed out.",
			Alert: "Wasn't you?", Button: "Reset it now",
		},
		notice(messages.NoticeSetupIssued): {
			Subject: "The administrator started a password reset", Heading: [2]string{"A password reset", "was started"},
			Lead: "The administrator started it. You'll get a setup code separately; use it to choose a new password.",
			Foot: "Didn't ask for this? Contact the administrator{contact} right away.",
		},
	},
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
