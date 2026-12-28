package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

func TestParallelCreatesGiveOneShop(t *testing.T) {
	s, pool := open(t)
	const n = 20
	var wg sync.WaitGroup
	ids := make([]string, n)
	created := make([]bool, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, c, err := s.Create(context.Background(), newShop("seller-1", ""))
			ids[i], created[i], errs[i] = got.ID, c, err
		}()
	}
	wg.Wait()
	winners := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Errorf("call %d returned %s, want %s", i, ids[i], ids[0])
		}
		if created[i] {
			winners++
		}
	}
	if winners != 1 {
		t.Errorf("created = true %d times, want 1", winners)
	}
	if got := count(t, pool, "shops"); got != 1 {
		t.Errorf("shops = %d, want 1", got)
	}
	if got := count(t, pool, "outbox_events"); got != 1 {
		t.Errorf("outbox rows = %d, want 1", got)
	}
}

func TestASlugBelongsToOneShop(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	if _, _, err := s.Create(ctx, newShop("seller-1", "nha-sach")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Create(ctx, newShop("seller-2", "nha-sach")); !errors.Is(err, store.ErrSlugTaken) {
		t.Fatalf("second = %v, want ErrSlugTaken", err)
	}
	if got := count(t, pool, "shops"); got != 1 {
		t.Errorf("shops = %d, want 1", got)
	}
	other, _, err := s.Create(ctx, newShop("seller-2", ""))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Change(ctx, other.ID, func(v *shop.Shop) error { v.Slug = "nha-sach"; return nil })
	if !errors.Is(err, store.ErrSlugTaken) {
		t.Errorf("update = %v, want ErrSlugTaken", err)
	}
}

func TestTwoUpdatesOfOneVersion(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	v, _, err := s.Create(ctx, newShop("seller-1", ""))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Update(ctx, v.ID, 1, func(x *shop.Shop) error {
				x.Tagline = []string{"one", "two"}[i]
				return nil
			})
		}()
	}
	wg.Wait()
	won, aborted := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case errors.Is(err, store.ErrVersion):
			aborted++
		default:
			t.Fatal(err)
		}
	}
	if won != 1 || aborted != 1 {
		t.Fatalf("won %d, aborted %d, want 1 and 1", won, aborted)
	}
	got, err := s.GetByID(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 {
		t.Errorf("version = %d, want 2", got.Version)
	}
	if n := count(t, pool, "outbox_events"); n != 2 {
		t.Errorf("outbox rows = %d, want 2", n)
	}
}

func TestAChangeThatChangesNothingWritesNothing(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	v, _, err := s.Create(ctx, newShop("seller-1", ""))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Update(ctx, v.ID, 1, func(*shop.Shop) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || count(t, pool, "outbox_events") != 1 {
		t.Errorf("version %d, outbox %d, want 1 and 1", got.Version, count(t, pool, "outbox_events"))
	}
	boom := errors.New("refused")
	if _, err := s.Change(ctx, v.ID, func(x *shop.Shop) error { x.Suspended = true; return boom }); !errors.Is(err, boom) {
		t.Fatalf("refused change = %v", err)
	}
	after, err := s.GetByID(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Suspended || after.Version != 1 {
		t.Errorf("a refused change was stored: %+v", after)
	}
	if _, err := s.Change(ctx, "nope", func(*shop.Shop) error { return nil }); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown shop = %v, want ErrNotFound", err)
	}
}

func TestShopsAreFoundByIdSlugAndOwner(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	v, _, err := s.Create(ctx, newShop("seller-1", "nha-sach"))
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := s.Create(ctx, newShop("seller-2", ""))
	if err != nil {
		t.Fatal(err)
	}
	for name, get := range map[string]func() (shop.Shop, error){
		"id":    func() (shop.Shop, error) { return s.GetByID(ctx, v.ID) },
		"slug":  func() (shop.Shop, error) { return s.GetBySlug(ctx, "nha-sach") },
		"owner": func() (shop.Shop, error) { return s.GetByOwner(ctx, "seller-1") },
	} {
		got, err := get()
		if err != nil || got != v {
			t.Errorf("by %s = %+v, %v, want %+v", name, got, err, v)
		}
	}
	if _, err := s.GetBySlug(ctx, "none"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown = %v", err)
	}
	batch, err := s.BatchGet(ctx, []string{v.ID, "unknown"}, []string{"seller-2", "nobody"})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, b := range batch {
		ids[b.ID] = true
		if b.WardCode != "" || b.SuspendReason != "" || b.Name == "" || b.Slug == "" || b.OwnerID == "" {
			t.Errorf("summary holds %+v", b)
		}
	}
	if len(batch) != 2 || !ids[v.ID] || !ids[other.ID] {
		t.Errorf("batch = %v", ids)
	}
}

func TestASecondRowOfAnOwnerIsRefused(t *testing.T) {
	// scenario: Open a shop: A second row is refused
	_, pool := open(t)
	insert := func() error {
		v := newShop("seller-1", "")
		_, err := pool.Exec(context.Background(), `INSERT INTO shops (shop_id, owner_id, name, slug, province_code, ward_code, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 1, '00004', now(), now())`, v.ID, v.OwnerID, v.Name, v.Slug)
		return err
	}
	if err := insert(); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if err := insert(); !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "shops_one_per_owner" {
		t.Errorf("second insert = %v", err)
	}
}
