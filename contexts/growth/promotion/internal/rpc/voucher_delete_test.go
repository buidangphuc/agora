package rpc_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func deleteVoucher(ctx context.Context, a *adminRig, id string) (*promotionv1.DeleteVoucherResponse, error) {
	return a.vc.DeleteVoucher(ctx, &promotionv1.DeleteVoucherRequest{VoucherId: id})
}

func (a *adminRig) stop(t *testing.T, id string) {
	t.Helper()
	if _, err := a.vouchers.Deactivate(t.Context(), id, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func (a *adminRig) publicCodes(t *testing.T) []string {
	t.Helper()
	resp, err := a.vc.ListVouchers(adminCtx(t), &promotionv1.ListVouchersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return codesOfProto(resp.GetVouchers())
}

func TestDeletingAnUnusedVoucherFreesItsCode(t *testing.T) {
	a := newAdminRig(t)
	v := a.create(t, "UNUSED", 5)
	a.stop(t, v.GetId())
	resp, err := deleteVoucher(adminCtx(t), a, v.GetId())
	if err != nil || resp.GetArchived() {
		t.Fatalf("DeleteVoucher = %v err=%v, want archived false", resp, err)
	}
	a.requireOneAudit(t, "voucher.delete", "UNUSED")
	if used := a.rec.got()[0].Metadata["used"]; used != "false" {
		t.Errorf("audit says used %q, want false", used)
	}
	if got := a.publicCodes(t); len(got) != 0 {
		t.Errorf("list after the deletion = %v, want none", got)
	}
	if again := a.create(t, "UNUSED", 7); again.GetId() == v.GetId() || !again.GetActive() {
		t.Errorf("the code came back as %v, want a new running voucher", again)
	}
}

func TestDeletingAUsedVoucherArchivesIt(t *testing.T) {
	a := newAdminRig(t)
	v := a.create(t, "USED", 5)
	a.use(t, "USED", 1)
	if err := save(authCtx(t, "user-a"), a.rig, v.GetId()); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute)
	if _, err := a.vouchers.Update(t.Context(), v.GetId(), store.VoucherUpdate{EndsAt: past}); err != nil {
		t.Fatal(err)
	}
	resp, err := deleteVoucher(adminCtx(t), a, v.GetId())
	if err != nil || !resp.GetArchived() {
		t.Fatalf("DeleteVoucher = %v err=%v, want archived true", resp, err)
	}
	a.requireOneAudit(t, "voucher.delete", "USED")
	if used := a.rec.got()[0].Metadata["used"]; used != "true" {
		t.Errorf("audit says used %q, want true", used)
	}

	reserve := func(id string) *promotionv1.ValidateAndReserveResponse {
		t.Helper()
		r, err := a.vc.ValidateAndReserve(orderSvcCtx(t), &promotionv1.ValidateAndReserveRequest{ReservationId: id, Code: "USED", BuyerId: "buyer-1", CartSubtotal: 1000})
		if err != nil {
			t.Fatalf("reserve %s: %v", id, err)
		}
		return r
	}
	if r := reserve("USED-res-a"); !r.GetValid() || r.GetDiscountAmount() != 9 || r.GetVoucherId() != v.GetId() {
		t.Errorf("replay after the archive = %v, want the stored discount of 9", r)
	}
	if r := reserve("fresh"); r.GetValid() || r.GetRefusal() != promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE {
		t.Errorf("new reservation after the archive = %v, want INACTIVE", r)
	}
	if got := a.publicCodes(t); len(got) != 0 {
		t.Errorf("list after the archive = %v, want none", got)
	}
	if got := myVouchers(t, a.rig, "user-a"); len(got) != 0 {
		t.Errorf("saved vouchers after the archive = %v, want none", codesOfProto(got))
	}
	if _, err := a.vc.GetVoucher(adminCtx(t), &promotionv1.GetVoucherRequest{Code: "USED"}); code(err) != codes.NotFound {
		t.Errorf("GetVoucher after the archive = %v, want NotFound", code(err))
	}
	if _, err := a.vc.CreateVoucher(adminCtx(t), platformVoucher("USED", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM)); code(err) != codes.AlreadyExists {
		t.Errorf("creating the code again = %v, want AlreadyExists", code(err))
	}
}

func TestOnlyAFinishedPlatformVoucherCanBeDeleted(t *testing.T) {
	a := newAdminRig(t)
	running := a.create(t, "RUNNING", 5).GetId()
	upcoming := seedPublic(t, a.rig, "UPCOMING", func(v *store.Voucher) { v.StartsAt = time.Now().Add(time.Hour) }).ID
	shop := seedPublic(t, a.rig, "SHOP", func(v *store.Voucher) { v.Scope, v.SellerID = 1, "seller-1" }).ID
	bound := seedOwned(t, a.rig, "BOUND", "user-a", nil).ID
	archived := a.create(t, "ARCHIVED", 5).GetId()
	a.use(t, "ARCHIVED", 1)
	for _, id := range []string{shop, bound, archived} {
		a.stop(t, id)
	}
	if _, err := deleteVoucher(adminCtx(t), a, archived); err != nil {
		t.Fatal(err)
	}
	a.auditDown(nil)
	for name, tc := range map[string]struct {
		id     string
		code   codes.Code
		reason string
	}{
		"running":  {running, codes.FailedPrecondition, "VOUCHER_NOT_DELETABLE"},
		"upcoming": {upcoming, codes.FailedPrecondition, "VOUCHER_NOT_DELETABLE"},
		"shop":     {shop, codes.FailedPrecondition, "VOUCHER_NOT_DELETABLE"},
		"bound":    {bound, codes.FailedPrecondition, "VOUCHER_NOT_DELETABLE"},
		"unknown":  {"no-such-id", codes.NotFound, ""},
		"archived": {archived, codes.NotFound, ""},
	} {
		if _, err := deleteVoucher(adminCtx(t), a, tc.id); code(err) != tc.code || voucherReason(err) != tc.reason {
			t.Errorf("%s: %v with %q, want %v with %q", name, code(err), voucherReason(err), tc.code, tc.reason)
		}
	}
	a.rec.requireNone(t, "refused deletions")
	got := a.publicCodes(t)
	slices.Sort(got)
	if !slices.Equal(got, []string{"RUNNING", "UPCOMING"}) {
		t.Errorf("list after the refusals = %v, want RUNNING and UPCOMING", got)
	}
	for _, id := range []string{shop, bound} {
		if _, err := a.vouchers.GetByID(t.Context(), id); err != nil {
			t.Errorf("a refused voucher is gone: %v", err)
		}
	}
}

func TestOnlyAPromotionAdminDeletesAVoucher(t *testing.T) {
	a := newAdminRig(t)
	v := a.create(t, "GUARDED", 5)
	a.stop(t, v.GetId())
	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"a visitor":                           {anonCtx(t), codes.Unauthenticated},
		"a seller":                            {sellerCtx(t), codes.PermissionDenied},
		"an admin without promotion.admin":    {authCtx(t, "admin-2", "admin"), codes.PermissionDenied},
		"promotion.admin without admin":       {authCtx(t, "admin-3", "promotion.admin"), codes.PermissionDenied},
		"the service that takes the vouchers": {orderSvcCtx(t), codes.PermissionDenied},
	} {
		if _, err := deleteVoucher(tc.ctx, a, v.GetId()); code(err) != tc.want {
			t.Errorf("%s: %v, want %v", name, code(err), tc.want)
		}
	}
	a.rec.requireNone(t, "denied deletions")
	if got := a.publicCodes(t); len(got) != 1 {
		t.Errorf("list after the denied deletions = %v, want the voucher", got)
	}
}

func TestNoVoucherIsDeletedWhileAuditIsDown(t *testing.T) {
	a := newAdminRig(t)
	v := a.create(t, "AUDITED", 5)
	a.stop(t, v.GetId())
	a.auditDown(errors.New("connection refused"))
	_, err := deleteVoucher(adminCtx(t), a, v.GetId())
	requireAuditUnavailableInfo(t, err)
	if got := a.publicCodes(t); len(got) != 1 {
		t.Errorf("list after the failed deletion = %v, want the voucher", got)
	}
}
