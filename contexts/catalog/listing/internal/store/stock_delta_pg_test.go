package store_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

func seedStocked(t *testing.T, repo *store.PostgresListingRepository, id string, stock int32, variants ...store.Variant) store.Listing {
	t.Helper()
	storetest.SeedShops(t, store.PoolOf(repo), "seller-1")
	out, err := repo.Create(t.Context(), store.Listing{
		ID: id, Title: "A", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-1", Stock: stock, Variants: variants,
	})
	if err != nil {
		t.Fatalf("seed %s: %v", id, err)
	}
	return out
}

func capturingEv(id string, written *store.Listing) store.EnqueueFn {
	return func(l store.Listing) (store.OutboxRow, error) {
		*written = l
		return modEv(id)(l)
	}
}

func variantByID(t *testing.T, l store.Listing, id string) store.Variant {
	t.Helper()
	for _, v := range l.Variants {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("variant %s not found in %+v", id, l.Variants)
	return store.Variant{}
}

func editOf(l store.Listing) store.Listing {
	l.LoadedStatus = l.Status
	l.LoadedUpdatedAt = l.UpdatedAt
	return l
}

// Scenario: A stale edit form does not restore sold stock
func TestUpdateTxDoesNotWriteStockFromTheRequest_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 10)
	if err := repo.ReserveStockIdempotent(ctx, "R1", "L1", "", 3, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	loaded, err := repo.Get(ctx, "L1")
	if err != nil {
		t.Fatal(err)
	}
	stale := editOf(loaded)
	stale.Title = "B"
	stale.Stock = 10
	var written store.Listing
	out, err := w.UpdateTx(ctx, stale, capturingEv("L1", &written))
	if err != nil {
		t.Fatalf("UpdateTx: %v", err)
	}
	if out.Stock != 7 || written.Stock != 7 {
		t.Fatalf("returned stock %d, outbox stock %d, want 7 and 7", out.Stock, written.Stock)
	}
	got, _ := repo.Get(ctx, "L1")
	if got.Stock != 7 || got.Title != "B" {
		t.Fatalf("stored stock %d title %q, want 7 and B", got.Stock, got.Title)
	}
}

// Scenario: A delta below zero is refused and nothing is written
func TestStockDeltaBelowZeroRollsBackUpdate_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 7)
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.Title = "B"
	edit.StockDelta = -8
	if _, err := w.UpdateTx(ctx, edit, modEv("L1")); !errors.Is(err, store.ErrStockBelowZero) {
		t.Fatalf("err = %v, want ErrStockBelowZero", err)
	}
	got, _ := repo.Get(ctx, "L1")
	if got.Stock != 7 || got.Title != "A" {
		t.Fatalf("stored stock %d title %q, want 7 and A", got.Stock, got.Title)
	}
	if n := outboxCount(t, pool, "L1"); n != 0 {
		t.Fatalf("outbox rows = %d, want 0", n)
	}
}

// Scenario: A delta of exactly minus the stock is accepted
func TestStockDeltaToExactlyZero_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 7)
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.StockDelta = -7
	out, err := w.UpdateTx(ctx, edit, modEv("L1"))
	if err != nil {
		t.Fatalf("UpdateTx: %v", err)
	}
	if out.Stock != 0 || pgStock(ctx, t, repo, "L1") != 0 {
		t.Fatalf("stock = %d, want 0", out.Stock)
	}
}

// Scenario: A delta that overflows is invalid
func TestStockDeltaOverflowInvalidArgument_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 2147483647)
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.StockDelta = 1
	if _, err := w.UpdateTx(ctx, edit, modEv("L1")); !errors.Is(err, store.ErrStockOverflow) {
		t.Fatalf("err = %v, want ErrStockOverflow", err)
	}
	if got := pgStock(ctx, t, repo, "L1"); got != 2147483647 {
		t.Fatalf("stock = %d, want unchanged", got)
	}
}

// Scenario: A delta cannot withdraw units held by a reservation
func TestStockDeltaCannotTakeReservedUnits_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 10)
	if err := repo.ReserveStockIdempotent(ctx, "R1", "L1", "", 4, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	loaded, _ := repo.Get(ctx, "L1")
	first := editOf(loaded)
	first.StockDelta = -7
	if _, err := w.UpdateTx(ctx, first, modEv("L1")); !errors.Is(err, store.ErrStockBelowZero) {
		t.Fatalf("first err = %v, want ErrStockBelowZero", err)
	}
	if got := pgStock(ctx, t, repo, "L1"); got != 6 {
		t.Fatalf("stock = %d, want 6", got)
	}
	loaded, _ = repo.Get(ctx, "L1")
	second := editOf(loaded)
	second.StockDelta = -6
	if _, err := w.UpdateTx(ctx, second, modEv("L1")); err != nil {
		t.Fatalf("second: %v", err)
	}
	if got := pgStock(ctx, t, repo, "L1"); got != 0 {
		t.Fatalf("stock = %d, want 0", got)
	}
	if _, err := repo.ReleaseReservation(ctx, "R1"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if got := pgStock(ctx, t, repo, "L1"); got != 4 {
		t.Fatalf("stock after release = %d, want 4", got)
	}
}

// Scenario: A sale and a restock racing both survive
func TestStockDeltaAndReserveRaceKeepsBoth_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	for i := 0; i < 8; i++ {
		id := uuid.NewString()
		seedStocked(t, repo, id, 10)
		loaded, _ := repo.Get(ctx, id)
		edit := editOf(loaded)
		edit.StockDelta = 5
		var wg sync.WaitGroup
		var uerr, rerr error
		wg.Add(2)
		go func() { defer wg.Done(); _, uerr = w.UpdateTx(ctx, edit, modEv(id)) }()
		go func() {
			defer wg.Done()
			rerr = repo.ReserveStockIdempotent(ctx, uuid.NewString(), id, "", 3, farFuture)
		}()
		wg.Wait()
		if uerr != nil || rerr != nil {
			t.Fatalf("update err %v, reserve err %v", uerr, rerr)
		}
		if got := pgStock(ctx, t, repo, id); got != 12 {
			t.Fatalf("round %d: stock = %d, want 12", i, got)
		}
	}
}

// Scenario: An update keeps variant ids and their stock
func TestUpdateKeepsVariantIdsAndStock_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seeded := seedStocked(t, repo, "L1", 0,
		store.Variant{ID: "V1", Name: "one", Stock: 5}, store.Variant{ID: "V2", Name: "two", Stock: 3})
	if err := repo.ReserveStockIdempotent(ctx, "R1", "L1", "V1", 2, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.Title = "B"
	edit.Variants = []store.Variant{{ID: "V1", Name: "one", Stock: 5}, {ID: "V2", Name: "two", Stock: 3}}
	out, err := w.UpdateTx(ctx, edit, modEv("L1"))
	if err != nil {
		t.Fatalf("UpdateTx: %v", err)
	}
	if len(out.Variants) != len(seeded.Variants) || variantByID(t, out, "V1").Stock != 3 || variantByID(t, out, "V2").Stock != 3 {
		t.Fatalf("variants = %+v, want ids kept with stock 3 and 3", out.Variants)
	}
	if _, err := repo.ReleaseReservation(ctx, "R1"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.Get(ctx, "L1")
	if variantByID(t, got, "V1").Stock != 5 {
		t.Fatalf("V1 stock after release = %d, want 5", variantByID(t, got, "V1").Stock)
	}
}

// Scenario: A new variant takes its initial stock
func TestUpdateInsertsNewVariantWithInitialStock_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 0, store.Variant{ID: "V1", Name: "one", Stock: 5})
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.Variants = []store.Variant{{ID: "V1", Name: "one", Stock: 99}, {Name: "fresh", Stock: 6}}
	out, err := w.UpdateTx(ctx, edit, modEv("L1"))
	if err != nil {
		t.Fatalf("UpdateTx: %v", err)
	}
	if len(out.Variants) != 2 {
		t.Fatalf("variants = %+v, want 2", out.Variants)
	}
	if variantByID(t, out, "V1").Stock != 5 {
		t.Fatalf("V1 stock = %d, want 5", variantByID(t, out, "V1").Stock)
	}
	fresh := out.Variants[1]
	if fresh.ID == "" || fresh.ID == "V1" || fresh.Name != "fresh" || fresh.Stock != 6 {
		t.Fatalf("new variant = %+v, want new id, name fresh, stock 6", fresh)
	}
}

// Scenario: A variant delta below zero rolls back the whole update
func TestVariantDeltaBelowZeroRollsBackEverything_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 5, store.Variant{ID: "V1", Name: "one", Stock: 3})
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.Title = "B"
	edit.StockDelta = 10
	edit.Variants = []store.Variant{{ID: "V1", Name: "one"}}
	edit.VariantStockDeltas = []store.VariantStockDelta{{VariantID: "V1", Delta: -4}}
	if _, err := w.UpdateTx(ctx, edit, modEv("L1")); !errors.Is(err, store.ErrStockBelowZero) {
		t.Fatalf("err = %v, want ErrStockBelowZero", err)
	}
	got, _ := repo.Get(ctx, "L1")
	if got.Title != "A" || got.Stock != 5 || variantByID(t, got, "V1").Stock != 3 {
		t.Fatalf("stored title %q stock %d V1 %d, want A, 5, 3", got.Title, got.Stock, variantByID(t, got, "V1").Stock)
	}
	if n := outboxCount(t, pool, "L1"); n != 0 {
		t.Fatalf("outbox rows = %d, want 0", n)
	}
}

// Scenario: A variant with an active reservation cannot be removed
func TestVariantRemovalRefusedWithActiveReservation_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 0,
		store.Variant{ID: "V1", Name: "one", Stock: 5}, store.Variant{ID: "V2", Name: "two", Stock: 3})
	if err := repo.ReserveStockIdempotent(ctx, "R1", "L1", "V1", 2, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	loaded, _ := repo.Get(ctx, "L1")
	edit := editOf(loaded)
	edit.Variants = []store.Variant{{ID: "V2", Name: "two"}}
	if _, err := w.UpdateTx(ctx, edit, modEv("L1")); !errors.Is(err, store.ErrVariantReserved) {
		t.Fatalf("err = %v, want ErrVariantReserved", err)
	}
	got, _ := repo.Get(ctx, "L1")
	if len(got.Variants) != 2 {
		t.Fatalf("variants = %+v, want both kept", got.Variants)
	}
	if _, err := repo.ReleaseReservation(ctx, "R1"); err != nil {
		t.Fatal(err)
	}
	loaded, _ = repo.Get(ctx, "L1")
	again := editOf(loaded)
	again.Variants = []store.Variant{{ID: "V2", Name: "two"}}
	out, err := w.UpdateTx(ctx, again, modEv("L1"))
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	if len(out.Variants) != 1 || out.Variants[0].ID != "V2" {
		t.Fatalf("variants = %+v, want only V2", out.Variants)
	}
}

// Scenario: A removal racing a reserve cannot lose the reservation
func TestVariantRemovalRacingReserve_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	for i := 0; i < 8; i++ {
		id := uuid.NewString()
		v1, v2 := uuid.NewString(), uuid.NewString()
		seedStocked(t, repo, id, 0, store.Variant{ID: v1, Name: "one", Stock: 5}, store.Variant{ID: v2, Name: "two", Stock: 5})
		loaded, _ := repo.Get(ctx, id)
		edit := editOf(loaded)
		edit.Variants = []store.Variant{{ID: v1, Name: "one"}}
		resID := uuid.NewString()
		var wg sync.WaitGroup
		var uerr, rerr error
		wg.Add(2)
		go func() { defer wg.Done(); _, uerr = w.UpdateTx(ctx, edit, modEv(id)) }()
		go func() {
			defer wg.Done()
			rerr = repo.ReserveStockIdempotent(ctx, resID, id, v2, 1, time.Now().Add(time.Hour))
		}()
		wg.Wait()
		if uerr == nil && rerr == nil {
			t.Fatalf("round %d: both succeeded, an active reservation now points at a removed variant", i)
		}
		if uerr != nil && !errors.Is(uerr, store.ErrVariantReserved) {
			t.Fatalf("round %d: update err = %v", i, uerr)
		}
		assertNoDanglingReservation(t, pool, id)
	}
}

func assertNoDanglingReservation(t *testing.T, pool *pgxpool.Pool, listingID string) {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM reservations r
		WHERE r.listing_id = $1 AND r.status = 'active' AND r.variant_id <> ''
		AND NOT EXISTS (SELECT 1 FROM listing_variants v WHERE v.id = r.variant_id)`, listingID).Scan(&n); err != nil {
		t.Fatalf("dangling query: %v", err)
	}
	if n != 0 {
		t.Fatalf("%d active reservation(s) point at a missing variant", n)
	}
}

// Scenario: A non-published listing cannot be reserved
func TestPG_ReserveStockIdempotent_NonPublishedRefused(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	for _, st := range []string{"draft", "pending_review", "rejected", "banned", "held"} {
		id := "L-" + st
		seedPGListing(ctx, t, repo, id, 5)
		if _, err := pool.Exec(ctx, `UPDATE listings SET status = $2 WHERE id = $1`, id, st); err != nil {
			t.Fatalf("force %s: %v", st, err)
		}
		if err := repo.ReserveStockIdempotent(ctx, "r-"+st, id, "", 1, farFuture); !errors.Is(err, store.ErrListingNotReservable) {
			t.Fatalf("%s: err = %v, want ErrListingNotReservable", st, err)
		}
		if got := pgStock(ctx, t, repo, id); got != 5 {
			t.Fatalf("%s: stock = %d, want 5", st, got)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM reservations WHERE listing_id = $1`, id).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: reservation rows = %d (err %v), want 0", st, n, err)
		}
	}
}

// Scenario: A retry after the listing left published stays a no-op
func TestPG_ReserveStockIdempotent_NonPublishedExistingIDNoop(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(ctx, t, repo, "L1", 5)
	if err := repo.ReserveStockIdempotent(ctx, "R", "L1", "", 2, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'banned' WHERE id = 'L1'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "R", "L1", "", 2, farFuture); err != nil {
		t.Fatalf("retry on banned listing: %v, want nil", err)
	}
	if got := pgStock(ctx, t, repo, "L1"); got != 3 {
		t.Fatalf("stock = %d, want 3", got)
	}
}

// Scenario: A ban committed first wins over a concurrent reserve
func TestPG_ReserveRacingBanNeverReservesBannedListing(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	for i := 0; i < 10; i++ {
		id := uuid.NewString()
		seedPGListing(ctx, t, repo, id, 5)
		resID := uuid.NewString()
		var banAt time.Time
		var wg sync.WaitGroup
		var rerr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'banned', updated_at = now() WHERE id = $1`, id); err != nil {
				t.Errorf("ban: %v", err)
			}
			banAt = time.Now()
		}()
		go func() {
			defer wg.Done()
			rerr = repo.ReserveStockIdempotent(ctx, resID, id, "", 1, farFuture)
		}()
		wg.Wait()
		if rerr != nil && !errors.Is(rerr, store.ErrListingNotReservable) {
			t.Fatalf("round %d: reserve err = %v", i, rerr)
		}
		var n int
		var created time.Time
		err := pool.QueryRow(ctx, `SELECT count(*), COALESCE(max(created_at), 'epoch') FROM reservations WHERE reservation_id = $1`, resID).Scan(&n, &created)
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 && rerr != nil {
			t.Fatalf("round %d: reserve failed but a reservation row exists", i)
		}
		if n == 0 && rerr == nil {
			t.Fatalf("round %d: reserve succeeded without a reservation row", i)
		}
		if n == 1 && created.After(banAt) {
			t.Fatalf("round %d: reservation created after the ban committed", i)
		}
	}
}
