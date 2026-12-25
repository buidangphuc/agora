package store_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func createPublic(t *testing.T, repo *store.PostgresVoucherRepository, code string, mod func(*store.Voucher)) store.Voucher {
	t.Helper()
	v := store.Voucher{Code: code, Scope: 2, DiscountType: 2, DiscountValue: 1000, Quota: 5, StartsAt: myNow.Add(-time.Hour), EndsAt: myNow.Add(time.Hour)}
	if mod != nil {
		mod(&v)
	}
	v, err := repo.Create(t.Context(), v)
	if err != nil {
		t.Fatalf("create %s: %v", code, err)
	}
	return v
}

func saveAll(t *testing.T, repo *store.PostgresVoucherRepository, user string, vouchers ...store.Voucher) {
	t.Helper()
	for _, v := range vouchers {
		if err := repo.Save(t.Context(), user, v.ID, myNow, 1000); err != nil {
			t.Fatalf("save %s: %v", v.Code, err)
		}
	}
}

func TestSavedVouchersFollowTheOwnedOnes(t *testing.T) {
	repo := store.NewPostgresVoucherRepository(newTestPool(t))
	ctx := t.Context()
	for i := range 2 {
		v := newUserVoucher(fmt.Sprintf("OWN-%d", i), "u1", myNow.Add(time.Duration(100+i)*time.Hour))
		v.Kind = store.VoucherKindStandard
		if _, err := repo.Create(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 60 {
		saveAll(t, repo, "u1", createPublic(t, repo, fmt.Sprintf("PUB-%02d", i), func(v *store.Voucher) { v.EndsAt = myNow.Add(time.Duration(60-i) * time.Minute) }))
	}
	stopped := createPublic(t, repo, "STOPPED", nil)
	ended := createPublic(t, repo, "ENDED", func(v *store.Voucher) { v.EndsAt = myNow.Add(time.Second) })
	usedUp := createPublic(t, repo, "USEDUP", func(v *store.Voucher) { v.Quota = 1 })
	later := createPublic(t, repo, "LATER", func(v *store.Voucher) { v.StartsAt = myNow.Add(time.Hour); v.EndsAt = myNow.Add(2 * time.Hour) })
	saveAll(t, repo, "u1", stopped, ended, usedUp, later)
	saveAll(t, repo, "u2", createPublic(t, repo, "OTHERS", nil))
	if _, err := repo.Deactivate(ctx, stopped.ID, myNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, ended.ID, store.VoucherUpdate{EndsAt: myNow}); err != nil {
		t.Fatal(err)
	}
	if err := repo.IncrementUsed(ctx, usedUp.ID, 1); err != nil {
		t.Fatal(err)
	}

	got, err := repo.ListForUser(ctx, "u1", myNow, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 50 || got[0].Code != "OWN-0" || got[1].Code != "OWN-1" || got[2].Code != "PUB-59" || got[49].Code != "PUB-12" {
		t.Fatalf("list of %d: %s, %s, %s .. %s, want 50: OWN-0, OWN-1, PUB-59 .. PUB-12", len(got), got[0].Code, got[1].Code, got[2].Code, got[len(got)-1].Code)
	}
	for _, v := range got {
		if v.Saved != strings.HasPrefix(v.Code, "PUB-") {
			t.Errorf("%s has saved=%v", v.Code, v.Saved)
		}
	}
}

func TestDeadSavesDoNotFillTheLimit(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresVoucherRepository(pool)
	ctx := t.Context()
	var saved []store.Voucher
	for i := range 100 {
		saved = append(saved, createPublic(t, repo, fmt.Sprintf("S-%03d", i), nil))
	}
	saveAll(t, repo, "u1", saved...)
	first, second := createPublic(t, repo, "FIRST", nil), createPublic(t, repo, "SECOND", nil)
	if err := repo.Save(ctx, "u1", first.ID, myNow, 100); !errors.Is(err, store.ErrSaveLimit) {
		t.Fatalf("the 101st save = %v, want ErrSaveLimit", err)
	}
	if _, err := repo.Deactivate(ctx, saved[0].ID, myNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, saved[1].ID, store.VoucherUpdate{EndsAt: myNow}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []store.Voucher{first, second} {
		if err := repo.Save(ctx, "u1", v.ID, myNow, 100); err != nil {
			t.Fatalf("save %s after two saves died: %v", v.Code, err)
		}
	}
	if n := erasureCount(t, pool, `SELECT count(*) FROM voucher_saves WHERE user_id = 'u1'`); n != 100 {
		t.Errorf("saves of u1 = %d, want 100 without the dead ones", n)
	}
	if err := repo.Save(ctx, "u1", "no-such-id", myNow, 1000); !errors.Is(err, store.ErrVoucherNotFound) {
		t.Errorf("saving an unknown voucher = %v, want ErrVoucherNotFound", err)
	}
}

func TestTheErasureDeletesTheSaves(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresVoucherRepository(pool)
	v := createPublic(t, repo, "SHARED", nil)
	saveAll(t, repo, "U", v)
	saveAll(t, repo, "W", v)
	before := voucherRows(t, pool, v.ID)
	if err := store.NewPostgresErasureRepository(pool).EraseUser(t.Context(), "U", erasedAt); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(t.Context(), "U", v.ID, myNow, 100); !errors.Is(err, store.ErrUserErased) {
		t.Errorf("save after the erasure = %v, want ErrUserErased", err)
	}
	if got := rowJSON(t, pool, `SELECT user_id FROM voucher_saves`); got != "W" {
		t.Errorf("saves after the erasure belong to %q, want W", got)
	}
	if got := voucherRows(t, pool, v.ID); got != before {
		t.Errorf("the voucher changed:\nbefore %s\nafter  %s", before, got)
	}
}
