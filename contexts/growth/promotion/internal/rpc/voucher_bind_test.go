package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func seedHold(t *testing.T, r *rig, code, reservationID string, quota int64) {
	t.Helper()
	now := time.Now()
	if _, err := r.vouchers.GetByCode(t.Context(), code); err != nil {
		if _, err := r.vouchers.Create(t.Context(), store.Voucher{
			Code: code, Scope: int32(promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM),
			DiscountType: int32(promotionv1.DiscountType_DISCOUNT_TYPE_FIXED), DiscountValue: 1000,
			Quota: quota, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		}, voucherRow); err != nil {
			t.Fatalf("seed voucher: %v", err)
		}
	}
	resp, err := r.vc.ValidateAndReserve(orderSvcCtx(t), &promotionv1.ValidateAndReserveRequest{
		ReservationId: reservationID, Code: code, BuyerId: "b-" + reservationID, CartSubtotal: 5000,
	})
	if err != nil || !resp.GetValid() {
		t.Fatalf("seed hold %s: %+v %v", reservationID, resp, err)
	}
}

func TestBindReservationRequiresServicePrincipal(t *testing.T) {
	r := startRig(t, rigOpts{})
	seedHold(t, r, "BINDAUTH", "o1", 5)
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"anonymous", anonCtx(t), codes.Unauthenticated},
		{"buyer", buyerCtx(t), codes.PermissionDenied},
		{"admin", adminCtx(t), codes.PermissionDenied},
		{"user holding promotion.reserve", authCtx(t, "buyer-1", "promotion.reserve"), codes.PermissionDenied},
		{"service without scope", principalCtx(t, "service-x", "service", "listing.read"), codes.PermissionDenied},
	} {
		_, err := r.vc.BindReservation(tc.ctx, &promotionv1.BindReservationRequest{ReservationId: "o1", OrderId: "ord-1"})
		if code(err) != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, code(err), tc.want)
		}
	}
	hold, err := r.reservations.GetByReservationID(t.Context(), "o1")
	if err != nil || hold.OrderID != "" || !hold.BoundAt.IsZero() {
		t.Fatalf("hold bound by a refused call: %+v err=%v", hold, err)
	}
	resp, err := r.vc.BindReservation(orderSvcCtx(t), &promotionv1.BindReservationRequest{ReservationId: "o1", OrderId: "ord-1"})
	if err != nil || !resp.GetBound() {
		t.Fatalf("service bind: %v %+v", err, resp)
	}
}

func TestBindReservationErrors(t *testing.T) {
	r := startRig(t, rigOpts{})
	seedHold(t, r, "BINDERR", "live", 10)
	seedHold(t, r, "BINDERR", "gone", 10)
	seedHold(t, r, "BINDERR", "taken", 10)
	if _, err := r.vc.ReleaseReservation(orderSvcCtx(t), &promotionv1.ReleaseReservationRequest{ReservationId: "gone"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.vc.BindReservation(orderSvcCtx(t), &promotionv1.BindReservationRequest{ReservationId: "taken", OrderId: "o-first"}); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 129)
	for _, tc := range []struct {
		name string
		req  *promotionv1.BindReservationRequest
		want codes.Code
	}{
		{"unknown", &promotionv1.BindReservationRequest{ReservationId: "nope", OrderId: "o1"}, codes.NotFound},
		{"released", &promotionv1.BindReservationRequest{ReservationId: "gone", OrderId: "o1"}, codes.FailedPrecondition},
		{"bound to another order", &promotionv1.BindReservationRequest{ReservationId: "taken", OrderId: "o-second"}, codes.FailedPrecondition},
		{"empty order id", &promotionv1.BindReservationRequest{ReservationId: "live", OrderId: ""}, codes.InvalidArgument},
		{"empty reservation id", &promotionv1.BindReservationRequest{ReservationId: "", OrderId: "o1"}, codes.InvalidArgument},
		{"oversized order id", &promotionv1.BindReservationRequest{ReservationId: "live", OrderId: long}, codes.InvalidArgument},
		{"oversized reservation id", &promotionv1.BindReservationRequest{ReservationId: long, OrderId: "o1"}, codes.InvalidArgument},
		{"same order again", &promotionv1.BindReservationRequest{ReservationId: "taken", OrderId: "o-first"}, codes.OK},
	} {
		resp, err := r.vc.BindReservation(orderSvcCtx(t), tc.req)
		if code(err) != tc.want {
			t.Errorf("%s: got %v, want %v (err=%v)", tc.name, code(err), tc.want, err)
		}
		if tc.want == codes.OK && !resp.GetBound() {
			t.Errorf("%s: bound=false", tc.name)
		}
	}
	for _, id := range []string{"live", "gone"} {
		hold, err := r.reservations.GetByReservationID(t.Context(), id)
		if err != nil || hold.OrderID != "" || !hold.BoundAt.IsZero() {
			t.Errorf("hold %s changed by a refused bind: %+v err=%v", id, hold, err)
		}
	}
	hold, _ := r.reservations.GetByReservationID(t.Context(), "taken")
	if hold.OrderID != "o-first" {
		t.Errorf("taken order id = %q, want o-first", hold.OrderID)
	}
}

func TestValidateAndReservePreviewWritesNothing(t *testing.T) {
	r := startRig(t, rigOpts{})
	now := time.Now()
	if _, err := r.vouchers.Create(t.Context(), store.Voucher{
		Code: "PREV", Scope: int32(promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM),
		DiscountType: int32(promotionv1.DiscountType_DISCOUNT_TYPE_FIXED), DiscountValue: 1000,
		Quota: 1, PerUserLimit: 1, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	}, voucherRow); err != nil {
		t.Fatal(err)
	}
	buyer := authCtx(t, "buyer-1", "listing.read")
	for i := 0; i < 5; i++ {
		resp, err := r.vc.ValidateAndReserve(buyer, &promotionv1.ValidateAndReserveRequest{
			ReservationId: "preview:buyer-1:PREV", Code: "PREV", CartSubtotal: 5000,
		})
		if err != nil || !resp.GetValid() || resp.GetDiscountAmount() != 1000 {
			t.Fatalf("preview %d: %+v %v", i, resp, err)
		}
	}
	if _, err := r.reservations.GetByReservationID(t.Context(), "preview:buyer-1:PREV"); err == nil {
		t.Fatal("preview left a hold")
	}
	resp, err := r.vc.ValidateAndReserve(orderSvcCtx(t), &promotionv1.ValidateAndReserveRequest{
		ReservationId: "real-1", Code: "PREV", BuyerId: "buyer-1", CartSubtotal: 5000,
	})
	if err != nil || !resp.GetValid() {
		t.Fatalf("service reserve after previews: %+v %v", resp, err)
	}
	resp, err = r.vc.ValidateAndReserve(buyer, &promotionv1.ValidateAndReserveRequest{
		ReservationId: "preview:buyer-1:PREV", Code: "PREV", CartSubtotal: 5000,
	})
	if err != nil || resp.GetValid() {
		t.Fatalf("preview of an exhausted voucher: %+v %v, want valid=false", resp, err)
	}
	if _, err := r.reservations.GetByReservationID(t.Context(), "preview:buyer-1:PREV"); err == nil {
		t.Fatal("refused preview left a hold")
	}
}
