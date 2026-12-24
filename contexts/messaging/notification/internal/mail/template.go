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

const verifyEmailSubject = "Xác nhận địa chỉ email cho tài khoản Agora"

const verifyEmailBody = `Xin chào,

Địa chỉ email này vừa được dùng cho một tài khoản Agora. Để xác nhận, hãy mở liên kết sau rồi bấm "Xác nhận email":

%s

Liên kết chỉ dùng được một lần và hết hạn lúc %s (giờ Việt Nam). Nếu bạn nhận được nhiều thư, chỉ liên kết trong thư mới nhất còn hiệu lực.

Nếu bạn không yêu cầu điều này, hãy bỏ qua thư này.
`

func Render(in Issued, buyerURL string) (Message, error) {
	if in.Purpose != identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL {
		return Message{}, ErrNoTemplate
	}
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		return Message{}, fmt.Errorf("load time zone: %w", err)
	}
	link := strings.TrimSuffix(buyerURL, "/") + "/verify-email#token=" + in.Token
	return Message{
		UserID:  in.UserID,
		To:      in.To,
		Subject: verifyEmailSubject,
		Body:    fmt.Sprintf(verifyEmailBody, link, in.ExpiresAt.In(loc).Format("15:04 02/01/2006")),
	}, nil
}
