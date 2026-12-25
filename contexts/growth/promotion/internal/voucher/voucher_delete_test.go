package voucher

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

type lateHolds struct {
	store.ReservationRepository
	err error
}

func (l lateHolds) Create(context.Context, store.Reservation) (store.Reservation, bool, error) {
	return store.Reservation{}, false, l.err
}

func (l lateHolds) CreateGuarded(context.Context, store.Reservation, store.ReserveGuard, time.Time) (store.Reservation, bool, error) {
	return store.Reservation{}, false, l.err
}

func TestAReservationThatLosesTheRaceIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		quota int64
		err   error
		want  promotionv1.VoucherRefusal
	}{
		"archived without a quota": {0, store.ErrVoucherInactive, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE},
		"archived with a quota":    {5, store.ErrVoucherInactive, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE},
		"removed without a quota":  {0, store.ErrVoucherNotFound, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_NOT_FOUND},
		"removed with a quota":     {5, store.ErrVoucherNotFound, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_NOT_FOUND},
	} {
		vouchers := storefake.NewInMemoryVoucherRepository()
		holds := lateHolds{storefake.NewInMemoryReservationRepositoryWithVouchers(vouchers), tc.err}
		svc := New(vouchers, holds, auditx.NewGate(&recordingAuditWriter{}, nil), nil)
		if _, err := vouchers.Create(t.Context(), store.Voucher{Code: "LATE", Scope: 2, DiscountType: 2, DiscountValue: 10, Quota: tc.quota}); err != nil {
			t.Fatal(err)
		}
		got, err := svc.ValidateAndReserve(t.Context(), "r1", "LATE", "b1", 1000, "")
		if err != nil || got.Valid || got.Refusal != tc.want {
			t.Errorf("%s: %+v err=%v, want the refusal %v", name, got, err, tc.want)
		}
	}
}

func TestTheDeletionAuditFollowsTheReservations(t *testing.T) {
	for name, tc := range map[string]struct {
		before, during bool
		want           string
	}{
		"no reservation":                        {false, false, "false"},
		"a reservation that is not counted yet": {true, false, "true"},
		"a reservation that arrives during it":  {false, true, "true"},
	} {
		vouchers, w := storefake.NewInMemoryVoucherRepository(), &recordingAuditWriter{}
		holds := storefake.NewInMemoryReservationRepositoryWithVouchers(vouchers)
		svc := New(vouchers, holds, auditx.NewGate(w, nil), nil)
		v, err := vouchers.Create(t.Context(), store.Voucher{Code: "HELD", Scope: 2, DiscountType: 2, DiscountValue: 10})
		if err != nil {
			t.Fatal(err)
		}
		hold := func() {
			if _, _, err := holds.Create(t.Context(), store.Reservation{ReservationID: "r1", VoucherID: v.ID, BuyerID: "b1"}); err != nil {
				t.Fatal(err)
			}
		}
		if tc.before {
			hold()
		}
		if _, err := vouchers.Deactivate(t.Context(), v.ID, adminNow); err != nil {
			t.Fatal(err)
		}
		svc.nowFn = func() time.Time {
			if tc.during {
				hold()
			}
			return adminNow
		}
		archived, err := svc.DeleteVoucher(t.Context(), DeleteVoucherParams{VoucherID: v.ID, AuditActorID: "admin-1"})
		if err != nil || archived != (tc.want == "true") {
			t.Errorf("%s: archived=%v err=%v, want archived %s", name, archived, err, tc.want)
		}
		if got := w.got(); len(got) != 1 || got[0].Metadata["used"] != tc.want {
			t.Errorf("%s: audit events = %+v, want one with used %s", name, got, tc.want)
		}
	}
}
