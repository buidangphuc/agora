package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func addressPG(t *testing.T) (*store.PostgresAddressRepository, store.Address, store.Address) {
	t.Helper()
	ctx := context.Background()
	pool := latestPool(t)
	seedUser(t, pool, "u-addr", "'{buyer}'")
	seedUser(t, pool, "u-addr-other", "'{buyer}'")
	repo := store.NewPostgresAddressRepository(pool)
	var made []store.Address
	for _, street := range []string{"1 Le Duan", "2 Le Duan"} {
		a, err := repo.Create(ctx, store.Address{UserID: "u-addr", RecipientName: "A", Phone: "+84901234567", Street: street, Province: 79, WardCode: "26740"})
		if err != nil {
			t.Fatalf("create address: %v", err)
		}
		made = append(made, a)
	}
	return repo, made[0], made[1]
}

func TestSetDefaultOnDeletedAddressKeepsCurrentDefault(t *testing.T) {
	ctx := context.Background()
	repo, first, second := addressPG(t)
	if err := repo.Delete(ctx, second.ID, "u-addr"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.SetDefault(ctx, second.ID, "u-addr"); !errors.Is(err, store.ErrAddressNotFound) {
		t.Fatalf("SetDefault(deleted) = %v, want ErrAddressNotFound", err)
	}
	got, err := repo.Get(ctx, first.ID, "u-addr")
	if err != nil || !got.IsDefault {
		t.Fatalf("first address = %+v, %v, want still default", got, err)
	}
}

func TestAddressListIsScopedToOwner(t *testing.T) {
	ctx := context.Background()
	repo, _, _ := addressPG(t)
	own, err := repo.List(ctx, "u-addr")
	if err != nil || len(own) != 2 {
		t.Fatalf("owner list = %d, %v, want 2", len(own), err)
	}
	other, err := repo.List(ctx, "u-addr-other")
	if err != nil || len(other) != 0 {
		t.Fatalf("another user sees %d addresses, %v", len(other), err)
	}
}

func TestAddressUnits_Postgres(t *testing.T) {
	ctx := context.Background()
	repo, first, _ := addressPG(t)
	first.Province, first.WardCode = 1, "00004"
	if _, err := repo.Update(ctx, first); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, err := repo.Get(ctx, first.ID, "u-addr"); err != nil || got.Province != 1 || got.WardCode != "00004" {
		t.Errorf("stored units = %d %q, %v, want 1 and 00004", got.Province, got.WardCode, err)
	}
	own, err := repo.List(ctx, "u-addr")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range own {
		if a.ID != first.ID && (a.Province != 79 || a.WardCode != "26740") {
			t.Errorf("the other address has %d %q", a.Province, a.WardCode)
		}
	}
	for _, bad := range []store.Address{{Province: 0, WardCode: "00004"}, {Province: 1, WardCode: ""}} {
		bad.UserID, bad.RecipientName, bad.Phone, bad.Street = "u-addr", "A", "0901234567", "s"
		if _, err := repo.Create(ctx, bad); err == nil {
			t.Errorf("the table took province %d and ward %q", bad.Province, bad.WardCode)
		}
	}
}
