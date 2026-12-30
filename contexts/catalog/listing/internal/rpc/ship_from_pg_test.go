package rpc_test

import (
	"testing"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const (
	daNang = identityv1.Province_PROVINCE_DA_NANG
	haNoi  = identityv1.Province_PROVINCE_HA_NOI
)

func (f shopFixture) moveShop(t *testing.T, province string) {
	t.Helper()
	if _, err := f.pool.Exec(t.Context(), `UPDATE shops_copy SET province = $2 WHERE shop_id = $1`, sellerShop, province); err != nil {
		t.Fatal(err)
	}
}

func (f shopFixture) publish(t *testing.T, id string) {
	t.Helper()
	if _, err := f.pool.Exec(t.Context(), `UPDATE listings SET status = 'published' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestAListingNamesTheProvinceOfItsShop(t *testing.T) {
	f := newShopFixture(t)
	f.moveShop(t, "da_nang")
	id := f.create(t, "").GetId()
	f.publish(t, id)
	batch, err := f.h.BatchGetListings(readerCtx(), &listingv1.BatchGetListingsRequest{Ids: []string{id}})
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
	reads := map[string]*listingv1.Listing{"get": f.get(t, id)}
	for name, items := range map[string][]*listingv1.Listing{"batch": batch.GetListings(), "list": all.GetListings(), "mine": mine.GetListings()} {
		if len(items) != 1 {
			t.Fatalf("%s returned %d listings, want 1", name, len(items))
		}
		reads[name] = items[0]
	}
	for name, l := range reads {
		if l.GetShipFromProvince() != daNang {
			t.Errorf("%s: ship_from_province = %v, want %v", name, l.GetShipFromProvince(), daNang)
		}
	}
}

func TestAMovedShopMovesItsListings(t *testing.T) {
	f := newShopFixture(t)
	f.moveShop(t, "da_nang")
	id := f.create(t, "").GetId()
	before := len(f.changes(t))
	f.moveShop(t, "ha_noi")
	if got := f.get(t, id).GetShipFromProvince(); got != haNoi {
		t.Errorf("ship_from_province = %v, want %v", got, haNoi)
	}
	if after := len(f.changes(t)); after != before {
		t.Errorf("ListingChanged events = %d, want %d", after, before)
	}
}

func TestASentProvinceIsIgnored(t *testing.T) {
	f := newShopFixture(t)
	f.moveShop(t, "da_nang")
	created, err := f.h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: &listingv1.Listing{
		Title: "Rain jacket", Currency: "VND", Price: 100, Stock: 3, ShipFromProvince: haNoi,
		Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := f.h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: created.GetListing().GetId(), Title: "Jacket", Currency: "VND", Price: 120, ShipFromProvince: haNoi,
		Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range map[string]*listingv1.Listing{"create": created.GetListing(), "update": updated.GetListing()} {
		if l.GetShipFromProvince() != daNang {
			t.Errorf("%s: ship_from_province = %v, want %v", name, l.GetShipFromProvince(), daNang)
		}
	}
	changes := f.changes(t)
	if len(changes) < 2 {
		t.Fatalf("ListingChanged events = %d, want at least 2", len(changes))
	}
	for i, c := range changes {
		if got := c.GetListing().GetShipFromProvince(); got != identityv1.Province_PROVINCE_UNSPECIFIED {
			t.Errorf("event %d: ship_from_province = %v, want none", i, got)
		}
	}
}

func TestAListingWithoutAShopCopyHasNoProvince(t *testing.T) {
	f := newShopFixture(t)
	id := f.create(t, "").GetId()
	if _, err := f.pool.Exec(t.Context(), `DELETE FROM shops_copy WHERE shop_id = $1`, sellerShop); err != nil {
		t.Fatal(err)
	}
	if got := f.get(t, id).GetShipFromProvince(); got != identityv1.Province_PROVINCE_UNSPECIFIED {
		t.Errorf("ship_from_province = %v, want none", got)
	}
}
