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
		a, err := repo.Create(ctx, store.Address{UserID: "u-addr", RecipientName: "A", Phone: "0901234567", Street: street, City: "HCM"})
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
