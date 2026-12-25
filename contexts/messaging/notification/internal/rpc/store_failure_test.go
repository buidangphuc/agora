package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func TestAFailedAlertOrPreferenceReadIsNeverShownAsSuccess(t *testing.T) {
	calls := map[string]struct {
		fail func(*env, error)
		call func(*env) (bool, error)
	}{
		"UnsubscribeAlert": {
			func(e *env, err error) { e.alerts.deleteErr = err },
			func(e *env) (bool, error) {
				res, err := e.h.UnsubscribeAlert(asUser("u1"), &notificationv1.UnsubscribeAlertRequest{SubscriptionId: "sub-1"})
				return res != nil, err
			},
		},
		"ListAlertSubscriptions": {
			func(e *env, err error) { e.alerts.listErr = err },
			func(e *env) (bool, error) {
				res, err := e.h.ListAlertSubscriptions(asUser("u1"), &notificationv1.ListAlertSubscriptionsRequest{})
				return res != nil, err
			},
		},
		"GetNotificationPrefs": {
			func(e *env, err error) { e.prefs.getErr = err },
			func(e *env) (bool, error) {
				res, err := e.h.GetNotificationPrefs(asUser("u1"), &notificationv1.GetNotificationPrefsRequest{})
				return res != nil, err
			},
		},
	}
	failures := []struct {
		name    string
		cause   error
		code    codes.Code
		message string
	}{
		{"store failure", errors.New("pq: connection refused 10.0.0.5"), codes.Internal, "internal error"},
		{"cancelled call", fmt.Errorf("query 10.0.0.5: %w", context.Canceled), codes.Canceled, ""},
	}
	for rpcName, c := range calls {
		for _, f := range failures {
			t.Run(rpcName+"/"+f.name, func(t *testing.T) {
				e := newEnv(t)
				c.fail(e, f.cause)
				answered, err := c.call(e)
				wantCode(t, rpcName, err, f.code)
				if answered {
					t.Error("the caller got a response next to the error")
				}
				message := status.Convert(err).Message()
				if message == f.cause.Error() || (f.message != "" && message != f.message) {
					t.Errorf("message = %q, want the cause hidden", message)
				}
			})
		}
	}
}
