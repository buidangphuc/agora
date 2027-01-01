package store_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

type stockKey struct{ listing, variant string }

type modelReservation struct {
	key      stockKey
	quantity int32
	expired  bool
	status   string
}

type stockModel struct {
	supply       map[stockKey]int64
	reservations map[string]*modelReservation
}

func (m *stockModel) stock(k stockKey) int64 {
	left := m.supply[k]
	for _, r := range m.reservations {
		if r.key == k && r.status != store.ReservationReleased {
			left -= int64(r.quantity)
		}
	}
	return left
}

func (m *stockModel) exists(k stockKey) bool {
	_, ok := m.supply[k]
	return ok
}

func (m *stockModel) reserve(id string, k stockKey, quantity int32, expired bool) error {
	if r, ok := m.reservations[id]; ok {
		switch {
		case r.status == store.ReservationReleased:
			return store.ErrReservationReleased
		case r.key != k || r.quantity != quantity:
			return store.ErrReservationMismatch
		}
		return nil
	}
	switch {
	case !m.exists(k) && k.variant == "":
		return store.ErrNotFound
	case !m.exists(k):
		return store.ErrVariantNotFound
	case m.stock(k) < int64(quantity):
		return store.ErrOutOfStock
	}
	m.reservations[id] = &modelReservation{key: k, quantity: quantity, expired: expired, status: store.ReservationActive}
	return nil
}

func (m *stockModel) commit(id string) error {
	r, ok := m.reservations[id]
	switch {
	case !ok:
		return store.ErrReservationNotFound
	case r.status == store.ReservationReleased:
		return store.ErrReservationReleased
	}
	r.status = store.ReservationCommitted
	return nil
}

func (m *stockModel) release(id string) store.ReleaseOutcome {
	r, ok := m.reservations[id]
	switch {
	case !ok:
		return store.ReleaseUnknown
	case r.status == store.ReservationReleased:
		return store.ReleaseNoOp
	}
	r.status = store.ReservationReleased
	return store.ReleaseApplied
}

func (m *stockModel) sweep() int {
	n := 0
	for _, r := range m.reservations {
		if r.status == store.ReservationActive && r.expired {
			r.status = store.ReservationReleased
			n++
		}
	}
	return n
}

func (m *stockModel) edit(deltas map[stockKey]int32) error {
	for k, d := range deltas {
		if m.stock(k)+int64(d) < 0 {
			return store.ErrStockBelowZero
		}
	}
	for k, d := range deltas {
		m.supply[k] += int64(d)
	}
	return nil
}

func (m *stockModel) removeVariant(k stockKey) error {
	for _, r := range m.reservations {
		if r.key == k && r.status == store.ReservationActive {
			return store.ErrVariantReserved
		}
	}
	delete(m.supply, k)
	return nil
}

func (m *stockModel) removeListing(id string) error {
	if !m.exists(stockKey{id, ""}) {
		return store.ErrNotFound
	}
	maps.DeleteFunc(m.supply, func(k stockKey, _ int64) bool { return k.listing == id })
	return nil
}

type stockSystem struct {
	name   string
	repo   store.ListingRepository
	writer store.TxWriter
}

func limitRapid(t *testing.T, checks, steps int) {
	t.Helper()
	for name, value := range map[string]int{"rapid.checks": checks, "rapid.steps": steps} {
		old := flag.Lookup(name).Value.String()
		if err := flag.Set(name, fmt.Sprint(value)); err != nil {
			t.Fatalf("set %s: %v", name, err)
		}
		t.Cleanup(func() { _ = flag.Set(name, old) })
	}
}

func storedReservations(ctx context.Context, t *rapid.T, pool *pgxpool.Pool) map[string]string {
	rows, err := pool.Query(ctx, `SELECT reservation_id, status FROM reservations`)
	if err != nil {
		t.Fatalf("query reservations: %v", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			t.Fatalf("scan reservation: %v", err)
		}
		out[id] = status
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read reservations: %v", err)
	}
	return out
}

func compareStock(ctx context.Context, t *rapid.T, sys stockSystem, m *stockModel, listings []string) {
	got := map[stockKey]int64{}
	for _, id := range listings {
		l, err := sys.repo.Get(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			t.Fatalf("%s: get %s: %v", sys.name, id, err)
		}
		got[stockKey{id, ""}] = int64(l.Stock)
		for _, v := range l.Variants {
			got[stockKey{id, v.ID}] = int64(v.Stock)
		}
	}
	want := map[stockKey]int64{}
	for k := range m.supply {
		want[k] = m.stock(k)
	}
	for k, stock := range got {
		if stock < 0 {
			t.Fatalf("%s: stock of %v is negative: %d", sys.name, k, stock)
		}
	}
	if !maps.Equal(got, want) {
		t.Fatalf("%s: stock rows = %v, want supply minus held units %v", sys.name, got, want)
	}
}

func TestProperty_StockIsSupplyMinusHeldReservations_Postgres(t *testing.T) {
	limitRapid(t, 100, 30)
	repo, pool := newPGRepo(t.Context(), t)
	pgWriter := modWriter(t, pool)
	storetest.SeedShops(t, pool, "seller-1")

	listings := []string{"L1", "L2"}
	variants := []string{"", "L1-a", "L1-b", "L2-a", "L2-b"}
	ids := make([]string, 12)
	for i := range ids {
		ids[i] = fmt.Sprintf("r%d", i)
	}

	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		for _, table := range []string{"reservations", "listings", "outbox_events"} {
			if _, err := pool.Exec(ctx, `DELETE FROM `+table); err != nil {
				rt.Fatalf("clear %s: %v", table, err)
			}
		}
		fake := storetest.NewInMemoryListingRepository(store.Listing{ID: "unused"})
		systems := []stockSystem{
			{"postgres", repo, pgWriter},
			{"in-memory", fake, storetest.NewInMemoryTxWriter(fake)},
		}
		model := &stockModel{supply: map[stockKey]int64{}, reservations: map[string]*modelReservation{}}
		initial := rapid.Int32Range(0, 12)
		for _, id := range listings {
			base, a, b := initial.Draw(rt, id), initial.Draw(rt, id+"-a"), initial.Draw(rt, id+"-b")
			model.supply[stockKey{id, ""}] = int64(base)
			model.supply[stockKey{id, id + "-a"}] = int64(a)
			model.supply[stockKey{id, id + "-b"}] = int64(b)
			for _, sys := range systems {
				if _, err := sys.repo.Create(ctx, store.Listing{
					ID: id, Title: id, Currency: "VND", Status: "published", SellerID: "seller-1", Stock: base,
					Variants: []store.Variant{{ID: id + "-a", Name: "a", Stock: a}, {ID: id + "-b", Name: "b", Stock: b}},
				}); err != nil {
					rt.Fatalf("%s: seed %s: %v", sys.name, id, err)
				}
			}
		}

		each := func(op string, want error, do func(stockSystem) error) {
			for _, sys := range systems {
				if err := do(sys); !errors.Is(err, want) {
					rt.Fatalf("%s: %s = %v, want %v", sys.name, op, err, want)
				}
			}
		}
		update := func(id string, change func(*store.Listing)) func(stockSystem) error {
			return func(sys stockSystem) error {
				loaded, err := sys.repo.Get(ctx, id)
				if err != nil {
					return err
				}
				edit := editOf(loaded)
				change(&edit)
				_, err = sys.writer.UpdateTx(ctx, edit, modEv(id))
				return err
			}
		}
		reserve := func(rt *rapid.T, expired bool) {
			id := rapid.SampledFrom(ids).Draw(rt, "reservation")
			k := stockKey{rapid.SampledFrom(listings).Draw(rt, "listing"), rapid.SampledFrom(variants).Draw(rt, "variant")}
			quantity := rapid.Int32Range(1, 5).Draw(rt, "quantity")
			expiresAt := time.Now().Add(time.Hour)
			if expired {
				expiresAt = time.Now().Add(-time.Hour)
			}
			each("reserve", model.reserve(id, k, quantity, expired), func(sys stockSystem) error {
				return sys.repo.ReserveStockIdempotent(ctx, id, k.listing, k.variant, quantity, expiresAt)
			})
		}

		rt.Repeat(map[string]func(*rapid.T){
			"reserve":         func(rt *rapid.T) { reserve(rt, false) },
			"reserve expired": func(rt *rapid.T) { reserve(rt, true) },
			"commit": func(rt *rapid.T) {
				id := rapid.SampledFrom(ids).Draw(rt, "reservation")
				each("commit", model.commit(id), func(sys stockSystem) error { return sys.repo.CommitReservation(ctx, id) })
			},
			"release": func(rt *rapid.T) {
				id := rapid.SampledFrom(ids).Draw(rt, "reservation")
				want := model.release(id)
				each("release", nil, func(sys stockSystem) error {
					got, err := sys.repo.ReleaseReservation(ctx, id)
					if err == nil && got != want {
						return fmt.Errorf("outcome %v, want %v", got, want)
					}
					return err
				})
			},
			"sweep": func(*rapid.T) {
				want := model.sweep()
				each("sweep", nil, func(sys stockSystem) error {
					got, err := sys.repo.SweepExpiredReservations(ctx, time.Now())
					if err == nil && got != want {
						return fmt.Errorf("released %d, want %d", got, want)
					}
					return err
				})
			},
			"edit stock": func(rt *rapid.T) {
				id := rapid.SampledFrom(listings).Draw(rt, "listing")
				if !model.exists(stockKey{id, ""}) {
					rt.Skip("listing deleted")
				}
				deltas := map[stockKey]int32{}
				for _, v := range []string{"", id + "-a", id + "-b"} {
					if k := (stockKey{id, v}); model.exists(k) {
						deltas[k] = rapid.Int32Range(-4, 6).Draw(rt, "delta "+v)
					}
				}
				each("edit stock", model.edit(deltas), update(id, func(l *store.Listing) {
					for k, d := range deltas {
						if k.variant == "" {
							l.StockDelta = d
						} else {
							l.VariantStockDeltas = append(l.VariantStockDeltas, store.VariantStockDelta{VariantID: k.variant, Delta: d})
						}
					}
				}))
			},
			"delete variant": func(rt *rapid.T) {
				id := rapid.SampledFrom(listings).Draw(rt, "listing")
				k := stockKey{id, id + rapid.SampledFrom([]string{"-a", "-b"}).Draw(rt, "variant")}
				if !model.exists(k) || rapid.IntRange(0, 2).Draw(rt, "rarely") != 2 {
					rt.Skip("no variant deletion")
				}
				each("delete variant", model.removeVariant(k), update(id, func(l *store.Listing) {
					var kept []store.Variant
					for _, v := range l.Variants {
						if v.ID != k.variant {
							kept = append(kept, v)
						}
					}
					l.Variants = kept
				}))
			},
			"delete listing": func(rt *rapid.T) {
				id := rapid.SampledFrom(listings).Draw(rt, "listing")
				if rapid.IntRange(0, 4).Draw(rt, "rarely") != 4 {
					rt.Skip("no listing deletion")
				}
				each("delete listing", model.removeListing(id), func(sys stockSystem) error {
					_, err := sys.writer.DeleteUnlockedTx(ctx, id, modEv(id))
					return err
				})
			},
			"": func(rt *rapid.T) {
				for _, sys := range systems {
					compareStock(ctx, rt, sys, model, listings)
				}
				want := map[string]string{}
				for id, r := range model.reservations {
					want[id] = r.status
				}
				if got := storedReservations(ctx, rt, pool); !maps.Equal(got, want) {
					rt.Fatalf("reservations = %v, want %v", got, want)
				}
			},
		})
	})
}

func TestPG_SweepReleasesEveryExpiredReservationWhenAListingOfTheBatchIsGone(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	past := time.Now().Add(-time.Minute)
	seedStocked(t, repo, "gone", 10, store.Variant{ID: "gone-a", Name: "a", Stock: 5})
	seedStocked(t, repo, "kept", 10, store.Variant{ID: "kept-a", Name: "a", Stock: 5})
	for _, r := range []struct{ id, listing, variant string }{
		{"r1", "gone", ""}, {"r2", "kept", ""}, {"r3", "gone", "gone-a"}, {"r4", "kept", "kept-a"},
	} {
		if err := repo.ReserveStockIdempotent(ctx, r.id, r.listing, r.variant, 2, past); err != nil {
			t.Fatalf("reserve %s: %v", r.id, err)
		}
	}
	if _, err := repo.Delete(ctx, "gone"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if n, err := repo.SweepExpiredReservations(ctx, time.Now()); err != nil || n != 4 {
		t.Fatalf("sweep n=%d err=%v, want 4/nil", n, err)
	}
	kept, err := repo.Get(ctx, "kept")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if kept.Stock != 10 || variantByID(t, kept, "kept-a").Stock != 5 {
		t.Fatalf("kept stock = %d and variant %+v, want 10 and 5 restored", kept.Stock, kept.Variants)
	}
	var active int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reservations WHERE status <> 'released'`).Scan(&active); err != nil || active != 0 {
		t.Fatalf("unreleased reservations = %d err=%v, want 0", active, err)
	}
}

func TestReturnsKeepTheUnits_Postgres(t *testing.T) {
	limitRapid(t, 60, 30)
	repo, pool := newPGRepo(t.Context(), t)
	storetest.SeedShops(t, pool, "seller-1")

	listings := []string{"L1", "L2", "L3"}
	ids := []string{"r0", "r1", "r2", "r3", "r4", "r5"}
	const supply = 12

	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		for _, table := range []string{"reservations", "listings", "outbox_events"} {
			if _, err := pool.Exec(ctx, `DELETE FROM `+table); err != nil {
				rt.Fatalf("clear %s: %v", table, err)
			}
		}
		for _, id := range listings {
			if _, err := repo.Create(ctx, store.Listing{
				ID: id, Title: id, Currency: "VND", Status: "published", SellerID: "seller-1", Stock: supply,
			}); err != nil {
				rt.Fatalf("seed %s: %v", id, err)
			}
		}
		for i, id := range ids[:4] {
			listing := listings[i%len(listings)]
			if err := repo.ReserveStockIdempotent(ctx, id, listing, "", 3, farFuture); err != nil {
				rt.Fatalf("reserve %s: %v", id, err)
			}
			if err := repo.CommitReservation(ctx, id); err != nil {
				rt.Fatalf("commit %s: %v", id, err)
			}
		}
		reservation := rapid.SampledFrom(ids)
		ops := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) func() error {
			id := reservation.Draw(rt, "reservation")
			listing := rapid.SampledFrom(listings).Draw(rt, "listing")
			quantity := rapid.Int32Range(1, 4).Draw(rt, "quantity")
			switch rapid.SampledFrom([]string{"reserve", "reserve expired", "reserve and commit", "return", "return two", "release", "sweep"}).Draw(rt, "op") {
			case "reserve":
				return func() error { return repo.ReserveStockIdempotent(ctx, id, listing, "", quantity, farFuture) }
			case "reserve expired":
				return func() error {
					return repo.ReserveStockIdempotent(ctx, id, listing, "", quantity, time.Now().Add(-time.Minute))
				}
			case "reserve and commit":
				return func() error {
					if err := repo.ReserveStockIdempotent(ctx, id, listing, "", quantity, farFuture); err != nil {
						return err
					}
					return repo.CommitReservation(ctx, id)
				}
			case "return":
				key := fmt.Sprintf("k%d", rapid.IntRange(0, 30).Draw(rt, "key"))
				return func() error { return repo.ReturnStock(ctx, key, []store.ReturnedUnits{units(id, quantity)}) }
			case "return two":
				key := fmt.Sprintf("pair%d", rapid.IntRange(0, 10).Draw(rt, "key"))
				second := reservation.Filter(func(s string) bool { return s != id }).Draw(rt, "second")
				return func() error {
					return repo.ReturnStock(ctx, key, []store.ReturnedUnits{units(id, 1), units(second, 1)})
				}
			case "release":
				return func() error {
					_, err := repo.ReleaseReservation(ctx, id)
					return err
				}
			}
			return func() error {
				_, err := repo.SweepExpiredReservations(ctx, time.Now())
				return err
			}
		}), 18, 48).Draw(rt, "ops")

		errs := make([]error, len(ops))
		var wg sync.WaitGroup
		for i := 0; i < len(ops); i += 6 {
			for j := i; j < min(i+6, len(ops)); j++ {
				wg.Go(func() { errs[j] = ops[j]() })
			}
			wg.Wait()
		}
		for i, err := range errs {
			if err != nil && !slices.ContainsFunc([]error{
				store.ErrOutOfStock, store.ErrReservationReleased, store.ErrReservationMismatch, store.ErrReservationNotFound,
				store.ErrReservationNotCommitted, store.ErrReturnKeyTaken, store.ErrReturnAboveReservation,
			}, func(want error) bool { return errors.Is(err, want) }) {
				rt.Fatalf("operation %d: %v", i, err)
			}
		}
		for _, id := range listings {
			var stock, held int64
			if err := pool.QueryRow(ctx, `SELECT stock, (
					SELECT COALESCE(sum(r.quantity - (SELECT COALESCE(sum(x.quantity), 0) FROM reservation_returns x WHERE x.reservation_id = r.reservation_id)), 0)
					FROM reservations r WHERE r.listing_id = l.id AND r.status <> 'released')
				FROM listings l WHERE l.id = $1`, id).Scan(&stock, &held); err != nil {
				rt.Fatalf("read %s: %v", id, err)
			}
			if stock < 0 || held < 0 || stock+held != supply {
				rt.Fatalf("%s: stock %d and held %d, want them to add up to %d", id, stock, held, supply)
			}
		}
	})
}
