package rpc_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestReserveStock_VariantOfAnotherListingIsNotFound_Postgres(t *testing.T) {
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(t.Context(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	repo := store.NewPostgresListingRepository(pool)
	for _, l := range []store.Listing{
		{ID: "L1", Title: "cheap", Currency: "VND", Price: 1, Status: "published", SellerID: "seller-a", Stock: 5, Variants: []store.Variant{{ID: "V1", Name: "one", Stock: 5}}},
		{ID: "L2", Title: "dear", Currency: "VND", Price: 900, Status: "published", SellerID: "seller-b", Stock: 5, Variants: []store.Variant{{ID: "V2", Name: "two", Stock: 5}}},
	} {
		if _, err := repo.Create(t.Context(), l); err != nil {
			t.Fatalf("seed %s: %v", l.ID, err)
		}
	}
	client := startServer(t, repo)
	ctx, cancel := serviceCtx(t)
	defer cancel()

	resp, err := client.ReserveStock(ctx, &listingv1.ReserveStockRequest{ReservationId: "r1", ListingId: "L1", VariantId: "V2", Quantity: 1})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("ReserveStock(L1, V2) = %v, %v, want NotFound", resp, err)
	}
	for _, id := range []string{"L1", "L2"} {
		got, err := repo.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if got.Stock != 5 || len(got.Variants) != 1 || got.Variants[0].Stock != 5 {
			t.Errorf("%s stock = %d variants %+v, want 5 and 5 unchanged", id, got.Stock, got.Variants)
		}
	}
}
