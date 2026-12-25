package listing_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

func drawPrice(rt *rapid.T, label string) int64 {
	return rapid.OneOf(
		rapid.Int64Range(1, 1_000_000_000_000),
		rapid.SampledFrom([]int64{math.MinInt64, -1, 0, 1, 1_000_000_000_000, 1_000_000_000_001, math.MaxInt64}),
		rapid.Int64(),
	).Draw(rt, label)
}

func drawVariantPrice(rt *rapid.T) int64 {
	return rapid.OneOf(
		rapid.Int64Range(0, 1_000_000_000_000),
		rapid.SampledFrom([]int64{math.MinInt64, -1, 0, 1_000_000_000_000, 1_000_000_000_001, math.MaxInt64}),
	).Draw(rt, "variant price")
}

func drawStock(rt *rapid.T, label string) int32 {
	return rapid.OneOf(rapid.Int32Range(0, math.MaxInt32), rapid.SampledFrom([]int32{math.MinInt32, -1, 0})).Draw(rt, label)
}

func drawPriced(rt *rapid.T, variantIDs []string) (l store.Listing, pricesValid, stocksValid bool) {
	l = store.Listing{Title: "Phone", Currency: "VND", Status: "draft", Price: drawPrice(rt, "price")}
	pricesValid = l.Price >= 1 && l.Price <= 1_000_000_000_000
	stocksValid = true
	for i, id := range variantIDs {
		v := store.Variant{ID: id, Name: fmt.Sprintf("v%d", i), Options: named(fmt.Sprintf("v%d", i)), Price: drawVariantPrice(rt), Stock: drawStock(rt, "variant stock")}
		pricesValid = pricesValid && v.Price >= 0 && v.Price <= 1_000_000_000_000
		if id == "" {
			stocksValid = stocksValid && v.Stock >= 0
		}
		l.Variants = append(l.Variants, v)
	}
	return l, pricesValid, stocksValid
}

func requireVerdict(rt *rapid.T, op string, err error, valid bool) {
	refused := errors.Is(err, listing.ErrPriceInvalid) || errors.Is(err, listing.ErrVariantPriceInvalid) || errors.Is(err, listing.ErrStockInvalid)
	if valid && err != nil || !valid && !refused {
		rt.Fatalf("%s with valid=%v = %v", op, valid, err)
	}
}

func TestProperty_ListingIsStoredExactlyWhenItsPricesAndStocksAreInRange(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		ctx := context.Background()
		seed := store.Listing{
			ID: "L-1", Title: "Phone", Currency: "VND", Status: "draft", SellerID: "seller-1", Price: 100, Stock: 3,
			Variants: []store.Variant{{ID: "V-1", Name: "Red", Options: named("Red"), Price: 100, Stock: 2}},
		}
		repo := storetest.NewInMemoryListingRepository(seed)
		writer := storetest.NewInMemoryTxWriter(repo)
		svc := listing.NewListingServiceWithOutbox(repo, writer)
		enqueue := func(l store.Listing) (store.OutboxRow, error) { return store.OutboxRow{AggregateID: l.ID}, nil }

		var err error
		var valid bool
		create := rapid.Bool().Draw(rt, "create")
		if create {
			l, pricesValid, stocksValid := drawPriced(rt, make([]string, rapid.IntRange(0, 3).Draw(rt, "variants")))
			l.Stock = drawStock(rt, "stock")
			valid = pricesValid && stocksValid && l.Stock >= 0
			_, err = svc.CreateWithEvent(ctx, l, "seller-1", enqueue)
		} else {
			l, pricesValid, stocksValid := drawPriced(rt, append([]string{"V-1"}, make([]string, rapid.IntRange(0, 2).Draw(rt, "new variants"))...))
			l.ID, l.Stock = "L-1", drawStock(rt, "ignored stock")
			valid = pricesValid && stocksValid
			_, err = svc.UpdateWithEvent(ctx, l, "seller-1", false, enqueue)
		}
		requireVerdict(rt, map[bool]string{true: "create", false: "update"}[create], err, valid)

		wantStored, wantEvents := int64(1), 0
		if valid {
			wantEvents = 1
			if create {
				wantStored = 2
			}
		}
		stored, cerr := repo.CountBySeller(ctx, "seller-1")
		if cerr != nil || stored != wantStored || len(writer.Rows()) != wantEvents {
			rt.Fatalf("stored listings = %d (%v) and events = %d, want %d and %d", stored, cerr, len(writer.Rows()), wantStored, wantEvents)
		}
		if !valid {
			got, gerr := repo.Get(ctx, "L-1")
			if gerr != nil || !reflect.DeepEqual(got, seed) {
				rt.Fatalf("listing after a refused write = %+v (%v), want it unchanged", got, gerr)
			}
		}
	})
}
