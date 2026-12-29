package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type shopFixture struct {
	h    *rpc.ListingHandler
	pool *pgxpool.Pool
	txw  *store.PgTxWriter
}

func newShopFixture(t *testing.T) shopFixture {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	outStore, err := outbox.NewStore(pool, "outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	storetest.SeedShops(t, pool, "seller-a", "seller-b")
	repo := store.NewPostgresListingRepository(pool)
	txw := store.NewPgTxWriter(pool, outStore)
	svc := listing.NewListingServiceWithOutbox(repo, txw).WithAudit(auditx.NewGate(&mhAudit{}, nil))
	return shopFixture{h: rpc.NewListingHandler(svc, nil, nil), pool: pool, txw: txw}
}

const sellerShop = "shop-seller-a"

func readerCtx() context.Context {
	return typedCtx("seller-a", "user", "listing.write", "listing.read")
}

func (f shopFixture) create(t *testing.T, sentShop string) *listingv1.Listing {
	t.Helper()
	res, err := f.h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: &listingv1.Listing{
		Title: "Rain jacket", Currency: "VND", Price: 100, Stock: 3, ShopId: sentShop,
		Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetListing()
}

func (f shopFixture) get(t *testing.T, id string) *listingv1.Listing {
	t.Helper()
	res, err := f.h.GetListing(readerCtx(), &listingv1.GetListingRequest{Id: id})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetListing()
}

func (f shopFixture) changes(t *testing.T) []*listingv1.ListingChanged {
	t.Helper()
	rows, err := f.pool.Query(t.Context(), `SELECT payload FROM outbox_events WHERE event_type = $1`, events.ListingChangedEventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []*listingv1.ListingChanged
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		_, msg := decodeProduced(t, store.OutboxRow{Payload: payload})
		out = append(out, msg.(*listingv1.ListingChanged))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryReadOfAListingNamesItsShop(t *testing.T) {
	f := newShopFixture(t)
	created := f.create(t, "")
	reads := map[string]*listingv1.Listing{"create": created, "get": f.get(t, created.GetId())}
	if _, err := f.pool.Exec(t.Context(), `UPDATE listings SET status = 'published' WHERE id = $1`, created.GetId()); err != nil {
		t.Fatal(err)
	}
	batch, err := f.h.BatchGetListings(readerCtx(), &listingv1.BatchGetListingsRequest{Ids: []string{created.GetId()}})
	if err != nil {
		t.Fatal(err)
	}
	all, err := f.h.ListListings(readerCtx(), &listingv1.ListListingsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := f.h.ListMyListings(readerCtx(), &listingv1.ListMyListingsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for name, items := range map[string][]*listingv1.Listing{"batch": batch.GetListings(), "list": all.GetListings(), "mine": mine.GetListings()} {
		if len(items) != 1 {
			t.Fatalf("%s returned %d listings, want 1", name, len(items))
		}
		reads[name] = items[0]
	}
	for name, l := range reads {
		if l.GetShopId() != sellerShop {
			t.Errorf("%s: shop_id = %q, want %q", name, l.GetShopId(), sellerShop)
		}
	}
}

func TestASentShopIsIgnored(t *testing.T) {
	f := newShopFixture(t)
	created := f.create(t, "shop-seller-b")
	res, err := f.h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: created.GetId(), Title: "Jacket", Currency: "VND", Price: 120, ShopId: "shop-seller-b",
		Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range map[string]*listingv1.Listing{"create": created, "update": res.GetListing(), "get": f.get(t, created.GetId())} {
		if l.GetShopId() != sellerShop {
			t.Errorf("%s: shop_id = %q, want %q", name, l.GetShopId(), sellerShop)
		}
	}
}

func TestEveryListingChangedNamesTheShop(t *testing.T) {
	f := newShopFixture(t)
	id := f.create(t, "").GetId()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: id, Title: "Jacket", Currency: "VND", Price: 100, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}})
	must(err)
	offers, err := f.h.BatchUpdateOffers(ownerCtx(), &listingv1.BatchUpdateOffersRequest{
		IdempotencyKey: "offer-1",
		Updates:        []*listingv1.OfferUpdate{{ListingId: id, Price: &listingv1.PriceChange{Price: 130, ExpectedPrice: 100}}},
	})
	must(err)
	if len(offers.GetResults()) != 1 {
		t.Fatalf("offer results = %v", offers.GetResults())
	}
	_, err = f.txw.HoldSellerListings(t.Context(), "seller-a", "E-hold", modT1, events.EnqueueChanged())
	must(err)
	_, err = f.txw.RestoreSellerListings(t.Context(), "seller-a", "E-restore", modT1.Add(time.Minute), events.EnqueueChanged())
	must(err)
	for version, status := range map[int64]string{2: "closed", 3: "active"} {
		must(f.txw.ApplyShop(t.Context(), store.Shop{
			ShopID: sellerShop, OwnerID: "seller-a", Status: status, Province: "ha_noi", Version: version,
		}, events.EnqueueChanged()))
	}
	_, err = f.h.ModerateListing(adminCtx(), modReq(id, decBan, listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT, ""))
	must(err)
	_, err = f.txw.EraseSellerListings(t.Context(), "seller-a", "E-erase", events.EnqueueDeleted())
	must(err)

	changes := f.changes(t)
	if len(changes) < 7 {
		t.Fatalf("ListingChanged events = %d, want at least 7", len(changes))
	}
	for i, c := range changes {
		if got := c.GetListing().GetShopId(); got != sellerShop {
			t.Errorf("event %d (%v, %v): shop_id = %q, want %q", i, c.GetChangeType(), c.GetListing().GetStatus(), got, sellerShop)
		}
	}
}
