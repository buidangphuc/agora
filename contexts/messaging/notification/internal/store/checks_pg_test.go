package store_test

import (
	"testing"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheChecksOfANoticeMatchTheContract(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).App)
	n := 0
	notice := func(kind, code int32) error {
		n++
		_, err := pool.Exec(t.Context(), `INSERT INTO notifications (id, user_id, type, code, audience) VALUES ($1, 'u', $2, $3, 1)`, string(rune('a'+n)), kind, code)
		return err
	}
	alert := func(kind int32) error {
		n++
		_, err := pool.Exec(t.Context(), `INSERT INTO alert_subscriptions (id, user_id, listing_id, type) VALUES ($1, 'u', $1, $2)`, string(rune('a'+n)), kind)
		return err
	}
	for kind, name := range notificationv1.NotificationType_name {
		if err := notice(kind, 1); kind != 0 && err != nil {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	for code, name := range notificationv1.NotificationCode_name {
		if err := notice(1, code); code != 0 && err != nil {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	for kind, name := range notificationv1.AlertType_name {
		if err := alert(kind); kind != 0 && err != nil {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	for name, err := range map[string]error{
		"an unspecified type":  notice(0, 1),
		"an unknown type":      notice(99, 1),
		"an unspecified code":  notice(1, 0),
		"an unknown code":      notice(1, 999),
		"an unspecified alert": alert(0),
		"an unknown alert":     alert(99),
	} {
		if err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
