package voucher

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

const reasonQuota = promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED

func (e *userEnv) quotaVoucher(t *testing.T, code string, quota int64, perUser int32) store.Voucher {
	t.Helper()
	return e.seed(t, store.Voucher{Code: code, DiscountValue: 1000, Quota: quota, PerUserLimit: perUser})
}

func (e *userEnv) mustBind(t *testing.T, id, order string) {
	t.Helper()
	ok, err := e.svc.BindReservation(t.Context(), id, order)
	if err != nil || !ok {
		t.Fatalf("bind %s to %s: ok=%v err=%v", id, order, ok, err)
	}
}

func TestQuotaCountsLiveHolds(t *testing.T) {
	e := newUserEnv(t)
	v := e.quotaVoucher(t, "Q2", 2, 0)
	if err := e.vrepo.IncrementUsed(t.Context(), v.ID, 1); err != nil {
		t.Fatal(err)
	}
	if got := e.reserve(t, "r1", "Q2", "b1", 5000); !got.Valid {
		t.Fatalf("r1 = %+v", got)
	}
	assertRefused(t, e.reserve(t, "r2", "Q2", "b2", 5000), reasonQuota)
	e.assertNoHold(t, "r2")
	if ok, err := e.svc.ReleaseReservation(t.Context(), "r1"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	if got := e.reserve(t, "r3", "Q2", "b2", 5000); !got.Valid {
		t.Fatalf("r3 after release = %+v", got)
	}
}

func TestExpiredHoldFreesQuota(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "Q1", 1, 0)
	if got := e.reserve(t, "r1", "Q1", "b1", 5000); !got.Valid {
		t.Fatalf("r1 = %+v", got)
	}
	e.at(userT0.Add(defaultHoldTTL - time.Second))
	assertRefused(t, e.reserve(t, "r2", "Q1", "b2", 5000), reasonQuota)
	e.at(userT0.Add(defaultHoldTTL))
	if got := e.reserve(t, "r3", "Q1", "b2", 5000); !got.Valid {
		t.Fatalf("r3 at expiry = %+v", got)
	}
}

func TestBoundHoldKeepsQuota(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "Q1", 1, 0)
	e.reserve(t, "r1", "Q1", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	e.at(userT0.Add(24 * time.Hour))
	assertRefused(t, e.reserve(t, "r2", "Q1", "b2", 5000), reasonQuota)
}

func TestZeroQuotaUnlimited(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "UNL", 0, 0)
	for i := 0; i < 50; i++ {
		id := "r" + string(rune('A'+i/26)) + string(rune('a'+i%26))
		if got := e.reserve(t, id, "UNL", "b"+id, 5000); !got.Valid {
			t.Fatalf("%s = %+v", id, got)
		}
	}
}

func TestBoundHoldCountsPastExpiry(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "PU1", 0, 1)
	e.reserve(t, "r1", "PU1", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	e.at(userT0.Add(defaultHoldTTL + time.Hour))
	assertRefused(t, e.reserve(t, "r2", "PU1", "b1", 5000), reasonPerUserLimit)
	if ok, err := e.svc.ReleaseReservation(t.Context(), "r1"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	if got := e.reserve(t, "r3", "PU1", "b1", 5000); !got.Valid {
		t.Fatalf("r3 = %+v", got)
	}
}

func TestCommitAcceptsBoundHoldPastExpiry(t *testing.T) {
	e := newUserEnv(t)
	v := e.quotaVoucher(t, "C1", 5, 0)
	e.reserve(t, "r1", "C1", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	e.at(userT0.Add(defaultHoldTTL + 24*time.Hour))
	ok, err := e.svc.CommitReservation(t.Context(), "r1")
	if err != nil || !ok {
		t.Fatalf("commit: %v %v", ok, err)
	}
	got, _ := e.vrepo.GetByID(t.Context(), v.ID)
	if got.Used != 1 {
		t.Fatalf("used = %d, want 1", got.Used)
	}
}

func TestCommitRefusesExpiredUnboundHold(t *testing.T) {
	e := newUserEnv(t)
	v := e.quotaVoucher(t, "C2", 5, 0)
	e.reserve(t, "r1", "C2", "b1", 5000)
	e.at(userT0.Add(defaultHoldTTL + time.Second))
	ok, err := e.svc.CommitReservation(t.Context(), "r1")
	if err != nil || ok {
		t.Fatalf("commit: ok=%v err=%v, want false", ok, err)
	}
	hold, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	if hold.Status != store.ReservationReserved {
		t.Fatalf("status = %q, want reserved", hold.Status)
	}
	got, _ := e.vrepo.GetByID(t.Context(), v.ID)
	if got.Used != 0 {
		t.Fatalf("used = %d, want 0", got.Used)
	}
}

func TestReleaseFreesBoundHoldQuota(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "RB", 1, 1)
	e.reserve(t, "r1", "RB", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	ok, err := e.svc.ReleaseReservation(t.Context(), "r1")
	if err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	hold, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	if hold.Status != store.ReservationReleased {
		t.Fatalf("status = %q, want released", hold.Status)
	}
	if got := e.reserve(t, "r2", "RB", "b1", 5000); !got.Valid {
		t.Fatalf("r2 = %+v", got)
	}
}

func TestCommitOfReleasedOrUnknownHoldRefused(t *testing.T) {
	e := newUserEnv(t)
	v := e.quotaVoucher(t, "CR", 5, 0)
	e.reserve(t, "r1", "CR", "b1", 5000)
	if ok, err := e.svc.ReleaseReservation(t.Context(), "r1"); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	for _, id := range []string{"r1", "never"} {
		if ok, err := e.svc.CommitReservation(t.Context(), id); err != nil || ok {
			t.Fatalf("commit %s: ok=%v err=%v, want false", id, ok, err)
		}
	}
	got, _ := e.vrepo.GetByID(t.Context(), v.ID)
	if got.Used != 0 {
		t.Fatalf("used = %d, want 0", got.Used)
	}
}

type failingIncrement struct {
	store.VoucherRepository
}

var errIncrement = errors.New("increment failed")

func (failingIncrement) IncrementUsed(context.Context, string, int64) error { return errIncrement }

func TestCommitRollsBackWhenIncrementFails(t *testing.T) {
	vrepo := storefake.NewInMemoryVoucherRepository()
	rrepo := storefake.NewInMemoryReservationRepositoryWithVouchers(failingIncrement{vrepo})
	svc := New(failingIncrement{vrepo}, rrepo, auditx.NewGate(&recordingAuditWriter{}, nil), (&eventLog{}).build, nil)
	svc.nowFn = func() time.Time { return userT0 }
	e := &userEnv{svc: svc, vrepo: vrepo, rrepo: rrepo, orders: &fakeOrders{}}
	e.quotaVoucher(t, "RB1", 5, 0)
	e.reserve(t, "r1", "RB1", "b1", 5000)
	ok, err := svc.CommitReservation(t.Context(), "r1")
	if !errors.Is(err, errIncrement) || ok {
		t.Fatalf("commit: ok=%v err=%v, want the increment error", ok, err)
	}
	hold, _ := rrepo.GetByReservationID(t.Context(), "r1")
	if hold.Status != store.ReservationReserved {
		t.Fatalf("status = %q, want reserved", hold.Status)
	}
}

func TestBindReservationBindsLiveHold(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B1", 5, 0)
	e.reserve(t, "r1", "B1", "b1", 5000)
	e.at(userT0.Add(defaultHoldTTL - time.Second))
	e.mustBind(t, "r1", "o1")
	hold, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	if hold.OrderID != "o1" || hold.BoundAt.IsZero() {
		t.Fatalf("hold = %+v, want order o1 and bound_at set", hold)
	}
}

func TestBindReservationIdempotent(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B2", 5, 0)
	e.reserve(t, "r1", "B2", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	first, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	e.at(userT0.Add(time.Minute))
	e.mustBind(t, "r1", "o1")
	second, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	if second != first {
		t.Fatalf("hold changed by repeat bind: %+v vs %+v", second, first)
	}
}

func TestBindReservationRefusesExpiredHold(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B3", 5, 0)
	e.reserve(t, "r1", "B3", "b1", 5000)
	e.at(userT0.Add(defaultHoldTTL))
	ok, err := e.svc.BindReservation(t.Context(), "r1", "o1")
	if !errors.Is(err, store.ErrReservationNotBindable) || ok {
		t.Fatalf("bind: ok=%v err=%v, want ErrReservationNotBindable", ok, err)
	}
	hold, _ := e.rrepo.GetByReservationID(t.Context(), "r1")
	if hold.OrderID != "" || !hold.BoundAt.IsZero() {
		t.Fatalf("hold bound despite refusal: %+v", hold)
	}
}

func TestBindReservationDoesNotNeedOrder(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B4", 5, 0)
	e.reserve(t, "r1", "B4", "b1", 5000)
	e.mustBind(t, "r1", "o-new")
	if n := e.orders.count(); n != 0 {
		t.Fatalf("order client calls = %d, want 0", n)
	}
}

func TestBindReservationCommittedSameOrder(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B5", 5, 0)
	e.reserve(t, "r1", "B5", "b1", 5000)
	e.mustBind(t, "r1", "o1")
	if ok, err := e.svc.CommitReservation(t.Context(), "r1"); err != nil || !ok {
		t.Fatalf("commit: %v %v", ok, err)
	}
	e.mustBind(t, "r1", "o1")
	if ok, err := e.svc.BindReservation(t.Context(), "r1", "o2"); !errors.Is(err, store.ErrReservationNotBindable) || ok {
		t.Fatalf("bind to other order: ok=%v err=%v, want ErrReservationNotBindable", ok, err)
	}
}

func TestBindReservationUnknownReleasedAndConflicting(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "B6", 5, 0)
	e.reserve(t, "r1", "B6", "b1", 5000)
	e.reserve(t, "r2", "B6", "b2", 5000)
	e.mustBind(t, "r2", "o2")
	if _, err := e.svc.ReleaseReservation(t.Context(), "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.BindReservation(t.Context(), "nope", "o"); !errors.Is(err, store.ErrReservationNotFound) {
		t.Fatalf("unknown = %v, want ErrReservationNotFound", err)
	}
	if _, err := e.svc.BindReservation(t.Context(), "r1", "o1"); !errors.Is(err, store.ErrReservationNotBindable) {
		t.Fatalf("released = %v, want ErrReservationNotBindable", err)
	}
	if _, err := e.svc.BindReservation(t.Context(), "r2", "o-other"); !errors.Is(err, store.ErrReservationNotBindable) {
		t.Fatalf("conflicting = %v, want ErrReservationNotBindable", err)
	}
}

func TestPreviewReportsQuotaExhausted(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "PQ", 1, 0)
	e.reserve(t, "r1", "PQ", "b2", 5000)
	got, err := e.svc.Preview(t.Context(), "PQ", "b1", 5000, "")
	if err != nil {
		t.Fatal(err)
	}
	assertRefused(t, got, reasonQuota)
	if got.Scope != scopePlatformWant {
		t.Fatalf("scope = %d, want %d", got.Scope, scopePlatformWant)
	}
	hold, err := e.rrepo.GetByReservationID(t.Context(), "r1")
	if err != nil || hold.Status != store.ReservationReserved {
		t.Fatalf("existing hold disturbed: %+v err=%v", hold, err)
	}
}

func TestPreviewDoesNotCountTowardPerUserLimit(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "PP", 5, 1)
	for i := 0; i < 2; i++ {
		got, err := e.svc.Preview(t.Context(), "PP", "b1", 5000, "")
		if err != nil || !got.Valid || got.DiscountAmount != 1000 {
			t.Fatalf("preview %d = %+v err=%v, want valid 1000", i, got, err)
		}
	}
	if got := e.reserve(t, "r1", "PP", "b1", 5000); !got.Valid {
		t.Fatalf("reserve after previews = %+v", got)
	}
	assertRefused(t, mustPreview(t, e, "PP", "b1"), reasonPerUserLimit)
}

func mustPreview(t *testing.T, e *userEnv, code, buyer string) ReserveResult {
	t.Helper()
	got, err := e.svc.Preview(t.Context(), code, buyer, 5000, "")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPreviewWritesNothing(t *testing.T) {
	e := newUserEnv(t)
	e.quotaVoucher(t, "PW", 1, 1)
	for i := 0; i < 5; i++ {
		if got := mustPreview(t, e, "PW", "b1"); !got.Valid {
			t.Fatalf("preview %d = %+v", i, got)
		}
	}
	if got := e.reserve(t, "r1", "PW", "b1", 5000); !got.Valid {
		t.Fatalf("reserve = %+v", got)
	}
}
