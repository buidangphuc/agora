package mail

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" //nolint:revive // the image has no time zone database

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

var ErrNoTemplate = errors.New("no mail template for the purpose")

const defaultLanguage = "vi"

type template struct {
	subject string
	path    string
	body    string
}

var templates = map[string]map[identityv1.AccountMailPurpose]template{
	defaultLanguage: {
		identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL: {
			subject: "Xác nhận địa chỉ email cho tài khoản Agora",
			path:    "/verify-email",
			body: `Xin chào,

Địa chỉ email này vừa được dùng cho một tài khoản Agora. Để xác nhận, hãy mở liên kết sau rồi bấm "Xác nhận email":

%s

Liên kết chỉ dùng được một lần và hết hạn lúc %s (giờ Việt Nam). Nếu bạn nhận được nhiều thư, chỉ liên kết trong thư mới nhất còn hiệu lực.

Nếu bạn không yêu cầu điều này, hãy bỏ qua thư này.
`,
		},
		identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD: {
			subject: "Đặt lại mật khẩu tài khoản Agora",
			path:    "/reset-password",
			body: `Xin chào,

Có người vừa yêu cầu đặt lại mật khẩu cho tài khoản Agora dùng địa chỉ email này. Để đặt mật khẩu mới, hãy mở liên kết sau:

%s

Liên kết chỉ dùng được một lần và hết hạn lúc %s (giờ Việt Nam). Nếu bạn nhận được nhiều thư, hãy dùng liên kết trong thư mới nhất. Khi mật khẩu được đổi, tài khoản sẽ bị đăng xuất khỏi mọi thiết bị.

Nếu bạn không yêu cầu điều này, hãy bỏ qua thư này. Mật khẩu hiện tại vẫn giữ nguyên.
`,
		},
	},
}

func Render(in Issued, buyerURL string) (Message, error) {
	tpl, ok := templates[defaultLanguage][in.Purpose]
	if !ok {
		return Message{}, ErrNoTemplate
	}
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		return Message{}, fmt.Errorf("load time zone: %w", err)
	}
	link := strings.TrimSuffix(buyerURL, "/") + tpl.path + "#token=" + in.Token
	return Message{
		UserID:  in.UserID,
		To:      in.To,
		Subject: tpl.subject,
		Body:    fmt.Sprintf(tpl.body, link, in.ExpiresAt.In(loc).Format("15:04 02/01/2006")),
	}, nil
}
