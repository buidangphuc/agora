package rpc_test

import (
	"context"
	"log/slog"
	"math"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func holdReq(checkout string, shares ...*promotionv1.XuShare) *promotionv1.HoldXuRequest {
	return &promotionv1.HoldXuRequest{CheckoutId: checkout, UserId: "buyer-1", Shares: shares}
}

func xuShare(order string, amount int64) *promotionv1.XuShare {
	return &promotionv1.XuShare{OrderId: order, AmountXu: amount}
}

func releaseOrder(order string) *promotionv1.ReleaseXuRequest {
	return &promotionv1.ReleaseXuRequest{Target: &promotionv1.ReleaseXuRequest_OrderId{OrderId: order}}
}

func reasonOf(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetDomain() + "/" + info.GetReason()
		}
	}
	return ""
}

func TestXuHoldCallsAreServiceOnly(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	calls := []struct {
		name string
		call func(context.Context) error
	}{
		{"GetXuBalance", func(ctx context.Context) error {
			_, err := c.GetXuBalance(ctx, &promotionv1.GetXuBalanceRequest{UserId: "buyer-1"})
			return err
		}},
		{"HoldXu", func(ctx context.Context) error { _, err := c.HoldXu(ctx, holdReq("c1", xuShare("o1", 50))); return err }},
		{"BindXu", func(ctx context.Context) error {
			_, err := c.BindXu(ctx, &promotionv1.BindXuRequest{CheckoutId: "c1"})
			return err
		}},
		{"ReleaseXu", func(ctx context.Context) error { _, err := c.ReleaseXu(ctx, releaseOrder("o1")); return err }},
	}
	for _, tc := range calls {
		for who, want := range map[string]struct {
			ctx  context.Context
			code codes.Code
		}{
			"visitor":                      {anonCtx(t), codes.Unauthenticated},
			"buyer":                        {buyerCtx(t), codes.PermissionDenied},
			"buyer with promotion.reserve": {authCtx(t, "buyer-1", "promotion.reserve"), codes.PermissionDenied},
			"admin":                        {adminCtx(t), codes.PermissionDenied},
			"service without the scope":    {principalCtx(t, "service-x", "service", "listing.read"), codes.PermissionDenied},
		} {
			if got := code(tc.call(want.ctx)); got != want.code {
				t.Errorf("%s of a %s = %v, want %v", tc.name, who, got, want.code)
			}
		}
	}
	for _, tc := range calls {
		if err := tc.call(orderSvcCtx(t)); err != nil {
			t.Errorf("%s of the order service: %v", tc.name, err)
		}
	}
	balance, err := c.GetXuBalance(orderSvcCtx(t), &promotionv1.GetXuBalanceRequest{UserId: "buyer-1"})
	if err != nil || balance.GetBalanceXu() != xuPerCheckIn {
		t.Errorf("balance after hold and release = %d, err=%v, want %d", balance.GetBalanceXu(), err, xuPerCheckIn)
	}
}

func TestHoldXuRefusesOtherSharesAndBadInput(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	svc := orderSvcCtx(t)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	if got, err := c.HoldXu(svc, holdReq("c1", xuShare("o1", 100))); err != nil || got.GetHeldXu() != 100 {
		t.Fatalf("hold = %v, err=%v", got, err)
	}
	for name, tc := range map[string]struct {
		req    *promotionv1.HoldXuRequest
		code   codes.Code
		reason string
	}{
		"other amount":       {holdReq("c1", xuShare("o1", 200)), codes.AlreadyExists, ""},
		"other user":         {&promotionv1.HoldXuRequest{CheckoutId: "c1", UserId: "buyer-2", Shares: []*promotionv1.XuShare{xuShare("o1", 100)}}, codes.AlreadyExists, ""},
		"order of another":   {holdReq("c2", xuShare("o1", 1)), codes.AlreadyExists, ""},
		"too few xu":         {holdReq("c3", xuShare("o3", 101)), codes.FailedPrecondition, "promotion.platform/XU_SHORT"},
		"negative share":     {holdReq("c4", xuShare("o4", -1)), codes.InvalidArgument, ""},
		"same order twice":   {holdReq("c4", xuShare("o4", 1), xuShare("o4", 1)), codes.InvalidArgument, ""},
		"sum over the int64": {holdReq("c4", xuShare("o4", math.MaxInt64), xuShare("o5", 1)), codes.InvalidArgument, ""},
		"no checkout":        {holdReq("", xuShare("o4", 1)), codes.InvalidArgument, ""},
		"no order":           {holdReq("c4", xuShare("", 1)), codes.InvalidArgument, ""},
		"no user":            {&promotionv1.HoldXuRequest{CheckoutId: "c4", Shares: []*promotionv1.XuShare{xuShare("o4", 1)}}, codes.InvalidArgument, ""},
	} {
		if _, err := c.HoldXu(svc, tc.req); code(err) != tc.code || reasonOf(err) != tc.reason {
			t.Errorf("%s = %v with reason %q, want %v with %q", name, code(err), reasonOf(err), tc.code, tc.reason)
		}
	}
	if got, err := c.HoldXu(svc, holdReq("c5", xuShare("o5", 0))); err != nil || got.GetHeldXu() != 0 {
		t.Errorf("a hold of only 0 = %v, err=%v, want 0", got, err)
	}
	if got, err := c.ReleaseXu(svc, releaseOrder("o1")); err != nil || got.GetReleasedXu() != 100 {
		t.Errorf("released %v, err=%v, want the first 100", got, err)
	}
	if _, err := c.BindXu(svc, &promotionv1.BindXuRequest{CheckoutId: "c1"}); code(err) != codes.FailedPrecondition || reasonOf(err) != "promotion.platform/XU_HOLD_ENDED" {
		t.Errorf("bind of a released hold = %v %q", code(err), reasonOf(err))
	}
	if _, err := c.BindXu(svc, &promotionv1.BindXuRequest{CheckoutId: "unknown"}); code(err) != codes.NotFound {
		t.Errorf("bind of an unknown checkout = %v, want NotFound", code(err))
	}
	if _, err := c.ReleaseXu(svc, &promotionv1.ReleaseXuRequest{}); code(err) != codes.InvalidArgument {
		t.Errorf("release without a target = %v, want InvalidArgument", code(err))
	}
}

func TestHoldXuOfAnErasedUserIsNotFound(t *testing.T) {
	pool := newPostgres(t)
	if err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret("s").EraseUser(t.Context(), "buyer-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	h := rpc.NewXuHandler(store.NewPostgresXuRepository(pool).WithTombstoneSecret("s"), xuPerCheckIn, slog.New(slog.DiscardHandler))
	c := promotionv1.NewXuServiceClient(startRig(t, rigOpts{xu: h}).conn)
	if _, err := c.HoldXu(orderSvcCtx(t), holdReq("c1", xuShare("o1", 1))); code(err) != codes.NotFound {
		t.Errorf("hold of an erased user = %v, want NotFound", code(err))
	}
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); code(err) != codes.NotFound {
		t.Errorf("check-in of an erased user = %v, want NotFound", code(err))
	}
}

func TestXuHistoryNamesSpendingAndReturns(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if _, err := c.HoldXu(orderSvcCtx(t), holdReq("c1", xuShare("o1", 50))); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if _, err := c.ReleaseXu(orderSvcCtx(t), releaseOrder("o1")); err != nil {
		t.Fatal(err)
	}
	got, err := c.ListMyXuEntries(buyerCtx(t), &promotionv1.ListMyXuEntriesRequest{})
	if err != nil || len(got.GetEntries()) != 3 {
		t.Fatalf("history = %v, err=%v", got, err)
	}
	if e := got.GetEntries()[0]; e.GetKind() != promotionv1.XuEntryKind_XU_ENTRY_KIND_RETURN || e.GetAmountXu() != 50 {
		t.Errorf("newest entry = %v, want a return of 50", e)
	}
	if e := got.GetEntries()[1]; e.GetKind() != promotionv1.XuEntryKind_XU_ENTRY_KIND_SPEND || e.GetAmountXu() != -50 {
		t.Errorf("second entry = %v, want a spending of 50", e)
	}
}

func TestAReturnForAnErasedBuyerBooksNothing(t *testing.T) {
	pool := newPostgres(t)
	now := sept(4, 3, 0)
	h := rpc.NewXuHandler(store.NewPostgresXuRepository(pool), xuPerCheckIn, slog.New(slog.DiscardHandler)).
		WithClock(func() time.Time { return now })
	c := promotionv1.NewXuServiceClient(startRig(t, rigOpts{xu: h}).conn)
	order := principalCtx(t, "service-order", "service", "promotion.reserve")
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.HoldXu(order, holdReq("c1", xuShare("o1", 50))); err != nil {
		t.Fatal(err)
	}
	if _, err := c.BindXu(order, &promotionv1.BindXuRequest{CheckoutId: "c1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret("secret").EraseUser(t.Context(), "buyer-1", now); err != nil {
		t.Fatal(err)
	}
	got, err := c.ReturnXu(order, &promotionv1.ReturnXuRequest{OrderId: "o1", RefundKey: "cancel:o1", AmountXu: 50})
	if err != nil || got.GetReturnedXu() != 0 {
		t.Fatalf("return of an erased buyer = %d, %v, want 0 and no error", got.GetReturnedXu(), err)
	}
	var booked int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM xu_returns`).Scan(&booked); err != nil || booked != 0 {
		t.Fatalf("%d returns booked, %v", booked, err)
	}
	_, err = c.ReturnXu(order, &promotionv1.ReturnXuRequest{OrderId: "none", RefundKey: "cancel:none", AmountXu: 50})
	if code(err) != codes.NotFound {
		t.Fatalf("return of an order without a hold = %v, want NotFound", err)
	}
}

func TestOnlyAServiceWithTheRightReturnsXu(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	for who, ctx := range map[string]context.Context{
		"buyer":                     buyerCtx(t),
		"staff":                     adminCtx(t),
		"service without the scope": principalCtx(t, "service-x", "service", "listing.read"),
	} {
		_, err := c.ReturnXu(ctx, &promotionv1.ReturnXuRequest{OrderId: "o1", RefundKey: "cancel:o1", AmountXu: 50})
		if code(err) != codes.PermissionDenied {
			t.Errorf("ReturnXu of a %s = %v, want PermissionDenied", who, err)
		}
	}
}
