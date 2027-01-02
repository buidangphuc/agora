package rpc_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func voucherReason(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

func seedPublic(t *testing.T, r *rig, code string, mod func(*store.Voucher)) store.Voucher {
	t.Helper()
	return seedOwned(t, r, code, "", func(v *store.Voucher) {
		v.Kind, v.Quota, v.PerUserLimit = store.VoucherKindStandard, 5, 0
		if mod != nil {
			mod(v)
		}
	})
}

func save(ctx context.Context, r *rig, id string) error {
	_, err := r.vc.SaveVoucher(ctx, &promotionv1.SaveVoucherRequest{VoucherId: id})
	return err
}

func myVouchers(t *testing.T, r *rig, user string) []*promotionv1.Voucher {
	t.Helper()
	resp, err := r.vc.ListMyVouchers(authCtx(t, user), &promotionv1.ListMyVouchersRequest{})
	if err != nil {
		t.Fatalf("ListMyVouchers of %s: %v", user, err)
	}
	return resp.GetVouchers()
}

func TestASavedVoucherIsListedUntilItIsRemoved(t *testing.T) {
	r := startRig(t, rigOpts{})
	v := seedPublic(t, r, "KEEP", nil)
	owned := seedOwned(t, r, "MINE", "user-a", nil)
	buyer := authCtx(t, "user-a")
	for range 2 {
		resp, err := r.vc.SaveVoucher(buyer, &promotionv1.SaveVoucherRequest{VoucherId: v.ID})
		if err != nil || !resp.GetVoucher().GetSaved() || resp.GetVoucher().GetCode() != "KEEP" {
			t.Fatalf("SaveVoucher = %v err=%v, want KEEP as saved", resp, err)
		}
	}
	got := myVouchers(t, r, "user-a")
	if fmt.Sprint(codesOfProto(got)) != "[MINE KEEP]" || got[0].GetSaved() || !got[1].GetSaved() {
		t.Fatalf("list = %v, want MINE and then KEEP, only KEEP saved", got)
	}
	if other := myVouchers(t, r, "user-b"); len(other) != 0 {
		t.Fatalf("user-b sees %v", codesOfProto(other))
	}
	for range 2 {
		if _, err := r.vc.UnsaveVoucher(buyer, &promotionv1.UnsaveVoucherRequest{VoucherId: v.ID}); err != nil {
			t.Fatalf("UnsaveVoucher: %v", err)
		}
	}
	if got := codesOfProto(myVouchers(t, r, "user-a")); fmt.Sprint(got) != "[MINE]" {
		t.Fatalf("list after the removal = %v, want [MINE]", got)
	}
	for _, id := range []string{v.ID, owned.ID} {
		if after, err := r.vouchers.GetByID(t.Context(), id); err != nil || after.Used != 0 || !after.Active {
			t.Errorf("voucher after saving = %+v err=%v, want it unchanged", after, err)
		}
	}
}

func TestOnlyAPublicRunningVoucherCanBeSaved(t *testing.T) {
	r := startRig(t, rigOpts{})
	now := time.Now()
	public := seedPublic(t, r, "PUBLIC", nil)
	stopped := seedPublic(t, r, "STOPPED", nil)
	if _, err := r.vouchers.Deactivate(t.Context(), stopped.ID, now); err != nil {
		t.Fatal(err)
	}
	ended := seedPublic(t, r, "ENDED", func(v *store.Voucher) { v.EndsAt = now })
	buyer := authCtx(t, "user-a")
	for name, tc := range map[string]struct {
		ctx    context.Context
		id     string
		code   codes.Code
		reason string
	}{
		"a visitor":                  {anonCtx(t), public.ID, codes.Unauthenticated, ""},
		"no principal":               {t.Context(), public.ID, codes.Unauthenticated, ""},
		"a service":                  {orderSvcCtx(t), public.ID, codes.PermissionDenied, ""},
		"a voucher of another buyer": {buyer, seedOwned(t, r, "THEIRS", "user-b", nil).ID, codes.NotFound, ""},
		"an own bound voucher":       {buyer, seedOwned(t, r, "OWN", "user-a", nil).ID, codes.FailedPrecondition, "VOUCHER_BOUND_TO_YOU"},
		"an unknown id":              {buyer, "no-such-id", codes.NotFound, ""},
		"a stopped voucher":          {buyer, stopped.ID, codes.FailedPrecondition, "VOUCHER_NOT_SAVABLE"},
		"an ended voucher":           {buyer, ended.ID, codes.FailedPrecondition, "VOUCHER_NOT_SAVABLE"},
	} {
		if err := save(tc.ctx, r, tc.id); code(err) != tc.code || voucherReason(err) != tc.reason {
			t.Errorf("%s: %v with the reason %q, want %v with %q", name, code(err), voucherReason(err), tc.code, tc.reason)
		}
	}
	for name, ctx := range map[string]context.Context{"a visitor": anonCtx(t), "a service": orderSvcCtx(t)} {
		if _, err := r.vc.UnsaveVoucher(ctx, &promotionv1.UnsaveVoucherRequest{VoucherId: public.ID}); code(err) != codes.Unauthenticated && code(err) != codes.PermissionDenied {
			t.Errorf("UnsaveVoucher of %s = %v, want a refusal", name, code(err))
		}
	}
	if got := codesOfProto(myVouchers(t, r, "user-a")); fmt.Sprint(got) != "[OWN]" {
		t.Errorf("list after the refusals = %v, want [OWN]", got)
	}
}

func TestAUserKeepsAtMost100Saves(t *testing.T) {
	r := startRig(t, rigOpts{})
	buyer := authCtx(t, "user-a")
	var first string
	for i := range 100 {
		v := seedPublic(t, r, fmt.Sprintf("S%03d", i), nil)
		if i == 0 {
			first = v.ID
		}
		if err := save(buyer, r, v.ID); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	more := seedPublic(t, r, "MORE", nil)
	if err := save(buyer, r, more.ID); code(err) != codes.FailedPrecondition || voucherReason(err) != "VOUCHER_SAVE_LIMIT" {
		t.Errorf("the 101st save = %v with %q, want FailedPrecondition with VOUCHER_SAVE_LIMIT", code(err), voucherReason(err))
	}
	if err := save(buyer, r, first); err != nil {
		t.Errorf("saving one of the 100 again: %v", err)
	}
	if err := save(authCtx(t, "user-b"), r, more.ID); err != nil {
		t.Errorf("the limit of user-a stops user-b: %v", err)
	}
}
