package rpc_test

import (
	"maps"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func wantReason(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code {
		t.Errorf("code = %v (%v), want %v", st.Code(), err, code)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetDomain() != "notification" || info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
				t.Errorf("info = %v, want %s %v", info, reason, metadata)
			}
			return
		}
	}
	t.Errorf("%v has no ErrorInfo, want %s", err, reason)
}

func TestSwitchingOffMoneyNamesItsReason(t *testing.T) {
	e := newEnv(t)
	money := notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY.String()
	_, err := e.h.UpdateNotificationPrefs(asUser("u1"), &notificationv1.UpdateNotificationPrefsRequest{
		Prefs: &notificationv1.NotificationPrefs{TypeEnabled: map[string]bool{money: false}},
	})
	wantReason(t, err, codes.InvalidArgument, "MONEY_NOTICES_MANDATORY", nil)
}
