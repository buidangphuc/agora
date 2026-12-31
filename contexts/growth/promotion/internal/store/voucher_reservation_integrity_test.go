package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func TestPostgresReservationBindCommitRelease(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	vrepo := store.NewPostgresVoucherRepository(pool)
	rrepo := store.NewPostgresReservationRepository(pool)
	v, err := vrepo.Create(ctx, store.Voucher{Code: "BIND1", Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 10, Active: true})
	if err != nil {
		t.Fatalf("voucher create: %v", err)
	}
	expires := now.Add(15 * time.Minute)
	hold := func(id string) {
		t.Helper()
		if _, created, err := rrepo.Create(ctx, store.Reservation{ReservationID: id, VoucherID: v.ID, BuyerID: "b-" + id, DiscountAmount: 10, Status: store.ReservationReserved, ExpiresAt: expires}); err != nil || !created {
			t.Fatalf("create %s: created=%v err=%v", id, created, err)
		}
	}
	used := func() int64 {
		t.Helper()
		got, err := vrepo.GetByID(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Used
	}
	live := func(at time.Time) int {
		t.Helper()
		n, err := rrepo.CountLive(ctx, v.ID, at)
		if err != nil {
			t.Fatalf("CountLive: %v", err)
		}
		return n
	}

	hold("a")
	if err := rrepo.Bind(ctx, "a", "o-a", expires.Add(time.Second)); !errors.Is(err, store.ErrReservationNotBindable) {
		t.Fatalf("bind after expiry = %v, want ErrReservationNotBindable", err)
	}
	if err := rrepo.Bind(ctx, "a", "o-a", expires.Add(-time.Second)); err != nil {
		t.Fatalf("bind live hold: %v", err)
	}
	if err := rrepo.Bind(ctx, "a", "o-a", expires.Add(time.Hour)); err != nil {
		t.Fatalf("repeat bind same order: %v", err)
	}
	if err := rrepo.Bind(ctx, "a", "o-other", expires.Add(-time.Second)); !errors.Is(err, store.ErrReservationNotBindable) {
		t.Fatalf("bind to another order = %v, want ErrReservationNotBindable", err)
	}
	if err := rrepo.Bind(ctx, "nope", "o", now); !errors.Is(err, store.ErrReservationNotFound) {
		t.Fatalf("bind unknown = %v, want ErrReservationNotFound", err)
	}
	got, err := rrepo.GetByReservationID(ctx, "a")
	if err != nil || got.OrderID != "o-a" || got.BoundAt.IsZero() {
		t.Fatalf("stored hold = %+v err=%v, want order o-a and bound_at set", got, err)
	}
	if n := live(expires.Add(24 * time.Hour)); n != 1 {
		t.Fatalf("bound hold live a day after expiry = %d, want 1", n)
	}

	ok, err := rrepo.Commit(ctx, "a", expires.Add(24*time.Hour))
	if err != nil || !ok {
		t.Fatalf("commit bound hold past expiry: ok=%v err=%v", ok, err)
	}
	if used() != 1 {
		t.Fatalf("used after commit = %d, want 1", used())
	}
	if ok, err := rrepo.Commit(ctx, "a", now); err != nil || !ok {
		t.Fatalf("repeat commit: ok=%v err=%v", ok, err)
	}
	if used() != 1 {
		t.Fatalf("used after repeat commit = %d, want 1", used())
	}
	if err := rrepo.Bind(ctx, "a", "o-a", now); err != nil {
		t.Fatalf("bind committed hold to same order: %v", err)
	}
	if ok, err := rrepo.Release(ctx, "a"); err != nil || !ok {
		t.Fatalf("release committed: ok=%v err=%v, want true", ok, err)
	}
	if used() != 0 {
		t.Fatalf("used after release of the committed hold = %d, want 0", used())
	}

	hold("b")
	if ok, err := rrepo.Commit(ctx, "b", expires.Add(time.Second)); err != nil || ok {
		t.Fatalf("commit expired unbound hold: ok=%v err=%v, want false", ok, err)
	}
	if used() != 0 {
		t.Fatalf("used after refused commit = %d, want 0", used())
	}
	if n := live(expires.Add(time.Second)); n != 0 {
		t.Fatalf("expired unbound hold live = %d, want 0", n)
	}
	if n := live(expires.Add(-time.Second)); n != 1 {
		t.Fatalf("unbound hold live before expiry = %d, want 1", n)
	}
	if ok, err := rrepo.Release(ctx, "b"); err != nil || !ok {
		t.Fatalf("release: ok=%v err=%v", ok, err)
	}
	if ok, err := rrepo.Release(ctx, "b"); err != nil || !ok {
		t.Fatalf("repeat release: ok=%v err=%v", ok, err)
	}
	if n := live(expires.Add(-time.Second)); n != 0 {
		t.Fatalf("released hold still counts toward the quota: live = %d", n)
	}
	if err := rrepo.Bind(ctx, "b", "o-b", now); !errors.Is(err, store.ErrReservationNotBindable) {
		t.Fatalf("bind released = %v, want ErrReservationNotBindable", err)
	}
	if ok, err := rrepo.Commit(ctx, "b", now); err != nil || ok {
		t.Fatalf("commit released: ok=%v err=%v, want false", ok, err)
	}
	if ok, err := rrepo.Commit(ctx, "missing", now); err != nil || ok {
		t.Fatalf("commit unknown: ok=%v err=%v, want false", ok, err)
	}
	if ok, err := rrepo.Release(ctx, "missing"); err != nil || ok {
		t.Fatalf("release unknown: ok=%v err=%v, want false", ok, err)
	}
	if used() != 0 {
		t.Fatalf("final used = %d, want 0", used())
	}
}

func TestPostgresReservationHeldBeforeDeactivationStillCommitsAndReleases(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	vrepo := store.NewPostgresVoucherRepository(pool)
	rrepo := store.NewPostgresReservationRepository(pool)
	v, err := vrepo.Create(ctx, store.Voucher{Code: "STOP1", Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 5, Active: true})
	if err != nil {
		t.Fatalf("voucher create: %v", err)
	}
	for _, id := range []string{"commit-me", "release-me"} {
		if _, _, err := rrepo.Create(ctx, store.Reservation{ReservationID: id, VoucherID: v.ID, BuyerID: "b-" + id, DiscountAmount: 10, Status: store.ReservationReserved, ExpiresAt: now.Add(15 * time.Minute)}); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	if stopped, err := vrepo.Deactivate(ctx, v.ID, now); err != nil || stopped.Active {
		t.Fatalf("Deactivate: %+v %v", stopped, err)
	}

	if ok, err := rrepo.Commit(ctx, "commit-me", now); err != nil || !ok {
		t.Fatalf("commit after deactivation: ok=%v err=%v", ok, err)
	}
	if ok, err := rrepo.Release(ctx, "release-me"); err != nil || !ok {
		t.Fatalf("release after deactivation: ok=%v err=%v", ok, err)
	}
	got, err := vrepo.GetByID(ctx, v.ID)
	if err != nil || got.Used != 1 {
		t.Fatalf("used = %d, %v; want 1", got.Used, err)
	}
}
