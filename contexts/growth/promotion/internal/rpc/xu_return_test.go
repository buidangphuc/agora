package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestOnlyAServiceReturnsXuOnce(t *testing.T) {
	now := sept(4, 3, 0)
	c := startXu(t, &now)
	if _, err := c.CheckIn(buyerCtx(t), &promotionv1.CheckInRequest{}); err != nil {
		t.Fatal(err)
	}
	svc := orderSvcCtx(t)
	if _, err := c.HoldXu(svc, holdReq("c1", xuShare("o1", 50))); err != nil {
		t.Fatal(err)
	}
	if _, err := c.BindXu(svc, &promotionv1.BindXuRequest{CheckoutId: "c1"}); err != nil {
		t.Fatal(err)
	}
	give := func(ctx context.Context, order, key string, amount int64) (int64, error) {
		resp, err := c.ReturnXu(ctx, &promotionv1.ReturnXuRequest{OrderId: order, RefundKey: key, AmountXu: amount})
		return resp.GetReturnedXu(), err
	}
	for who, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"visitor":                   {anonCtx(t), codes.Unauthenticated},
		"buyer":                     {buyerCtx(t), codes.PermissionDenied},
		"admin":                     {adminCtx(t), codes.PermissionDenied},
		"service without the scope": {principalCtx(t, "service-x", "service", "listing.read"), codes.PermissionDenied},
	} {
		if _, err := give(tc.ctx, "o1", "return:a", 20); code(err) != tc.want {
			t.Errorf("%s: %v, want %v", who, err, tc.want)
		}
	}
	for _, step := range []struct {
		key          string
		amount, want int64
	}{{"return:a", 20, 20}, {"return:a", 20, 0}, {"return:b", 40, 30}} {
		if got, err := give(svc, "o1", step.key, step.amount); err != nil || got != step.want {
			t.Errorf("%s of %d = %d, %v, want %d", step.key, step.amount, got, err, step.want)
		}
	}
	if _, err := give(svc, "nobody", "return:a", 1); code(err) != codes.NotFound {
		t.Errorf("an unknown order: %v, want NotFound", err)
	}
	for name, err := range map[string]error{
		"no order":  func() error { _, err := give(svc, "", "return:a", 1); return err }(),
		"no key":    func() error { _, err := give(svc, "o1", "", 1); return err }(),
		"no amount": func() error { _, err := give(svc, "o1", "return:c", 0); return err }(),
	} {
		if code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
}
