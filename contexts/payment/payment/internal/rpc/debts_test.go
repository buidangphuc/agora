package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestDebtsNeedWalletView(t *testing.T) {
	w := newAdjustWorld(t)
	for i, seller := range []string{"seller-1", "seller-2"} {
		w.sale(t, "order-"+seller, seller, 1000)
		if _, err := w.h.CreateAdjustment(adjusterCtx(), correction(seller, "sale:order-"+seller, -1500, 1000, seller)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	list := func(ctx context.Context, cursor string) (*paymentv1.ListSellerDebtsResponse, error) {
		req := &paymentv1.ListSellerDebtsRequest{}
		req.Page = pageOf(1, cursor)
		return w.h.ListSellerDebts(ctx, req)
	}
	if _, err := list(context.Background(), ""); status.Code(err) != codes.Unauthenticated {
		t.Errorf("a visitor: %v", err)
	}
	for who, ctx := range map[string]context.Context{
		"the seller":  sellerCtx("seller-1"),
		"payout.view": principalCtx("staff-2", auth.TypeUser, staffperm.PayoutView),
		"a service":   principalCtx("svc", auth.TypeService, staffperm.WalletView),
	} {
		if _, err := list(ctx, ""); status.Code(err) != codes.PermissionDenied {
			t.Errorf("%s: %v", who, err)
		}
	}
	view := principalCtx("staff-3", auth.TypeUser, staffperm.WalletView)
	first, err := list(view, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.GetPage().GetTotal() != 2 || len(first.GetDebts()) != 1 || first.GetPage().GetNextCursor() == "" {
		t.Fatalf("first page %v", first)
	}
	d := first.GetDebts()[0]
	if d.GetId() == "" || d.GetSellerId() != "seller-1" || d.GetAmount() != 500 || d.GetPeakAmount() != 500 ||
		d.GetCause() != paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_CORRECTION || d.GetOrderId() != "order-seller-1" ||
		d.GetOpenedAt() == nil || d.GetOpenPayouts() != 0 {
		t.Errorf("debt %v", d)
	}
	second, err := list(view, first.GetPage().GetNextCursor())
	if err != nil || len(second.GetDebts()) != 1 || second.GetDebts()[0].GetSellerId() != "seller-2" || second.GetPage().GetNextCursor() != "" {
		t.Errorf("second page %v, %v", second, err)
	}
}

func pageOf(size int32, cursor string) *commonv1.PageRequest {
	return &commonv1.PageRequest{PageSize: size, Cursor: cursor}
}
