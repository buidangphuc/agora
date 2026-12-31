package mail_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const testToken = "tok_ABCDEFGHIJKLMNOPQRSTUVWXYZ-0123456789ab"

func issued() mail.Issued {
	return mail.Issued{
		Purpose:   identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL,
		UserID:    "user-1",
		To:        "an.nguyen@example.com",
		Token:     testToken,
		ExpiresAt: time.Date(2026, 12, 24, 18, 5, 0, 0, time.UTC),
	}
}

// Scenario: Account email: The verification text holds the link and no user-supplied text
func TestVerifyEmailTemplate(t *testing.T) {
	for _, base := range []string{"https://shop.example", "https://shop.example/"} {
		m, err := mail.Render(issued(), base)
		if err != nil {
			t.Fatal(err)
		}
		if m.UserID != "user-1" || m.To != "an.nguyen@example.com" {
			t.Fatalf("recipient = %q, %q", m.UserID, m.To)
		}
		if m.Subject != "Xác nhận địa chỉ email cho tài khoản Agora" || strings.ContainsAny(m.Subject, "\r\n") {
			t.Errorf("subject = %q", m.Subject)
		}
		for _, want := range []string{
			"\nhttps://shop.example/verify-email#token=" + testToken + "\n",
			"01:05 25/12/2026",
			"giờ Việt Nam",
			"thư mới nhất",
			"bỏ qua thư này",
		} {
			if !strings.Contains(m.Body, want) {
				t.Errorf("body lacks %q:\n%s", want, m.Body)
			}
		}
		for _, leaked := range []string{"an.nguyen", "user-1"} {
			if strings.Contains(m.Subject+m.Body, leaked) {
				t.Errorf("the text contains %q", leaked)
			}
		}
	}
}

// Scenario: Password reset: The reset text holds the link and no user-supplied text
func TestResetPasswordTemplate(t *testing.T) {
	in := issued()
	in.Purpose = identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD
	for _, base := range []string{"https://shop.example", "https://shop.example/"} {
		m, err := mail.Render(in, base)
		if err != nil {
			t.Fatal(err)
		}
		if m.UserID != "user-1" || m.To != "an.nguyen@example.com" {
			t.Fatalf("recipient = %q, %q", m.UserID, m.To)
		}
		if m.Subject != "Đặt lại mật khẩu tài khoản Agora" || strings.ContainsAny(m.Subject, "\r\n") {
			t.Errorf("subject = %q", m.Subject)
		}
		for _, want := range []string{
			"\nhttps://shop.example/reset-password#token=" + testToken + "\n",
			"01:05 25/12/2026",
			"giờ Việt Nam",
			"một lần",
			"thư mới nhất",
			"đăng xuất khỏi mọi thiết bị",
			"bỏ qua thư này",
		} {
			if !strings.Contains(m.Body, want) {
				t.Errorf("body lacks %q:\n%s", want, m.Body)
			}
		}
		for _, wrong := range []string{"an.nguyen", "user-1", "verify-email"} {
			if strings.Contains(m.Subject+m.Body, wrong) {
				t.Errorf("the text contains %q", wrong)
			}
		}
	}
}

// Scenario: Account email: A malformed mail request is dead-lettered
func TestRenderRefusesAPurposeWithoutATemplate(t *testing.T) {
	in := issued()
	in.Purpose = 99
	if _, err := mail.Render(in, "https://shop.example"); !errors.Is(err, mail.ErrNoTemplate) {
		t.Fatalf("err = %v, want ErrNoTemplate", err)
	}
}

func TestTheMailTextsAreKeptByteForByte(t *testing.T) {
	verify := "Xin chào,\n\nĐịa chỉ email này vừa được dùng cho một tài khoản Agora. Để xác nhận, hãy mở liên kết sau rồi bấm \"Xác nhận email\":\n\nhttps://shop.example/verify-email#token=" + testToken +
		"\n\nLiên kết chỉ dùng được một lần và hết hạn lúc 01:05 25/12/2026 (giờ Việt Nam). Nếu bạn nhận được nhiều thư, chỉ liên kết trong thư mới nhất còn hiệu lực.\n\nNếu bạn không yêu cầu điều này, hãy bỏ qua thư này.\n"
	reset := "Xin chào,\n\nCó người vừa yêu cầu đặt lại mật khẩu cho tài khoản Agora dùng địa chỉ email này. Để đặt mật khẩu mới, hãy mở liên kết sau:\n\nhttps://shop.example/reset-password#token=" + testToken +
		"\n\nLiên kết chỉ dùng được một lần và hết hạn lúc 01:05 25/12/2026 (giờ Việt Nam). Nếu bạn nhận được nhiều thư, hãy dùng liên kết trong thư mới nhất. Khi mật khẩu được đổi, tài khoản sẽ bị đăng xuất khỏi mọi thiết bị.\n\nNếu bạn không yêu cầu điều này, hãy bỏ qua thư này. Mật khẩu hiện tại vẫn giữ nguyên.\n"
	for purpose, want := range map[identityv1.AccountMailPurpose]string{
		identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL:   verify,
		identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD: reset,
	} {
		in := issued()
		in.Purpose = purpose
		m, err := mail.Render(in, "https://shop.example")
		if err != nil {
			t.Fatal(err)
		}
		if m.Body != want {
			t.Errorf("%s body = %q", purpose, m.Body)
		}
	}
}

func TestEveryLanguageHasATemplateForEveryPurpose(t *testing.T) {
	if got := mail.Languages(); len(got) != 1 || got[0] != "vi" || mail.DefaultLanguage != "vi" {
		t.Fatalf("languages = %q, default = %q, want vi only", got, mail.DefaultLanguage)
	}
	for _, language := range mail.Languages() {
		for number, name := range identityv1.AccountMailPurpose_name {
			purpose := identityv1.AccountMailPurpose(number)
			if purpose == identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_UNSPECIFIED {
				continue
			}
			if !mail.HasTemplate(language, purpose) {
				t.Errorf("no %s template for %s", language, name)
			}
		}
	}
}
