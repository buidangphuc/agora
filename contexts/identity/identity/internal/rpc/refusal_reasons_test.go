package rpc_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func identityReasons(t *testing.T, err error) []string {
	t.Helper()
	var out []string
	for _, d := range status.Convert(err).Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok || info.GetDomain() != "identity" || len(info.GetMetadata()) != 0 {
			t.Fatalf("detail = %v, want an ErrorInfo of the domain identity without metadata", d)
		}
		out = append(out, info.GetReason())
	}
	return out
}

func TestChangePasswordNamesAWrongCurrentPassword(t *testing.T) {
	e := newForcedEnv(t)
	err := e.change(t, e.labID, "wrong-old-pw", "brand-new-pw")
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("err = %v, want PermissionDenied", err)
	}
	if got := identityReasons(t, err); !slices.Equal(got, []string{"CURRENT_PASSWORD_WRONG"}) {
		t.Errorf("reasons = %v, want CURRENT_PASSWORD_WRONG", got)
	}
}

func TestRegisterNamesTheRefusedField(t *testing.T) {
	h, _ := consentRegisterHandler(t, []string{"2026-11"}, []string{"p-9"})
	for want, req := range map[string]*identityv1.RegisterRequest{
		"TERMS_OUTDATED":          registerReq("dora", "2026-05", "p-9"),
		"PRIVACY_POLICY_OUTDATED": registerReq("dora", "2026-11", "p-8"),
	} {
		_, err := h.Register(context.Background(), req)
		if got := identityReasons(t, err); status.Code(err) != codes.InvalidArgument || !slices.Equal(got, []string{want}) {
			t.Errorf("err = %v with reasons %v, want InvalidArgument with %s", err, got, want)
		}
	}
}

func TestRegisterNamesARefusedEmail(t *testing.T) {
	_, err := newEmailEnv(t).auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: storetest.Phone("erin"), Password: "password123", Role: "buyer", Email: "no-address"})
	if got := identityReasons(t, err); status.Code(err) != codes.InvalidArgument || !slices.Equal(got, []string{"EMAIL_INVALID"}) {
		t.Errorf("err = %v with reasons %v, want InvalidArgument with EMAIL_INVALID", err, got)
	}
}

func TestRequestAccountDeletionNamesEveryBlocker(t *testing.T) {
	for name, tc := range map[string]struct {
		user   upstream.UserObligations
		payout upstream.PayoutObligations
		want   []string
	}{
		"buyer order":    {user: upstream.UserObligations{OpenBuyerOrders: 1}, want: []string{"OPEN_ORDERS"}},
		"seller order":   {user: upstream.UserObligations{OpenSellerOrders: 1}, want: []string{"OPEN_ORDERS"}},
		"return":         {user: upstream.UserObligations{OpenReturns: 1}, want: []string{"OPEN_RETURNS"}},
		"refund":         {user: upstream.UserObligations{OpenRefunds: 1}, want: []string{"OPEN_REFUNDS"}},
		"held balance":   {payout: upstream.PayoutObligations{HeldBalance: 5}, want: []string{"WALLET_BALANCE"}},
		"wallet debt":    {payout: upstream.PayoutObligations{DebtBalance: 5}, want: []string{"WALLET_DEBT"}},
		"pending payout": {payout: upstream.PayoutObligations{PendingPayouts: 1}, want: []string{"PENDING_PAYOUTS"}},
		"all of them": {
			user:   upstream.UserObligations{OpenBuyerOrders: 1, OpenReturns: 1},
			payout: upstream.PayoutObligations{AvailableBalance: 5, PendingPayouts: 1},
			want:   []string{"OPEN_ORDERS", "OPEN_RETURNS", "WALLET_BALANCE", "PENDING_PAYOUTS"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, repo, ob := newDeletion(t, "u-1")
			ob.user["u-1"], ob.payout["u-1"] = tc.user, tc.payout
			_, err := request(sessCtx("u-1", "sess-A"), h, delPassword)
			if status.Code(err) != codes.FailedPrecondition || repo.pending("u-1") {
				t.Fatalf("err = %v pending=%v, want FailedPrecondition and nothing scheduled", err, repo.pending("u-1"))
			}
			if got := identityReasons(t, err); !slices.Equal(got, tc.want) {
				t.Errorf("reasons = %v, want %v", got, tc.want)
			}
		})
	}
}
