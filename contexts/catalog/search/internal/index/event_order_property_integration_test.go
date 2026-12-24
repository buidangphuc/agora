package index_test

import (
	"context"
	"flag"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

type listingEvent struct {
	kind     string
	at       int64
	title    string
	price    int64
	stock    int32
	variants map[string]int32
	sold     int64
	rating   float64
	reviews  int64
}

type variantState struct {
	stock   int64
	inStock bool
}

type listingState struct {
	status, title             string
	price, version, createdAt int64
	stock, stockVersion       int64
	variants                  map[string]variantState
	sold, salesVersion        int64
	rating                    float64
	reviews, ratingVersion    int64
}

func newestState(history []listingEvent) listingState {
	s := listingState{variants: map[string]variantState{}}
	for _, ev := range history {
		switch ev.kind {
		case "deleted":
			return listingState{status: "deleted", version: ev.at, variants: map[string]variantState{}}
		case "sales":
			s.sold, s.salesVersion = ev.sold, ev.at
			continue
		case "rating":
			s.rating, s.reviews, s.ratingVersion = ev.rating, ev.reviews, ev.at
			continue
		case "created":
			s.createdAt = ev.at
		}
		if ev.kind != "stock" {
			s.status, s.title, s.price, s.version = "published", ev.title, ev.price, ev.at
		}
		s.stock, s.stockVersion = int64(ev.stock), ev.at
		for id, stock := range ev.variants {
			s.variants[id] = variantState{int64(stock), stock > 0}
		}
	}
	return s
}

func storedState(t *testing.T, url, name, id string) listingState {
	t.Helper()
	src := mustSource(t, url, name, id)
	s := listingState{variants: map[string]variantState{}}
	s.status, _ = src["status"].(string)
	s.title, _ = src["title"].(string)
	s.rating, _ = src["rating_avg"].(float64)
	for field, into := range map[string]*int64{
		"price": &s.price, "version": &s.version, "created_at": &s.createdAt,
		"stock": &s.stock, "stock_version": &s.stockVersion,
		"sold_count": &s.sold, "sales_version": &s.salesVersion,
		"review_count": &s.reviews, "rating_version": &s.ratingVersion,
	} {
		*into, _ = num(src, field)
	}
	skus, _ := src["skus"].([]any)
	for _, raw := range skus {
		m, _ := raw.(map[string]any)
		variant, _ := m["variant_id"].(string)
		stock, _ := num(m, "stock")
		inStock, _ := m["is_in_stock"].(bool)
		s.variants[variant] = variantState{stock, inStock}
	}
	return s
}

func deliver(t *testing.T, idx *index.OpenSearchIndex, id string, ev listingEvent) {
	t.Helper()
	switch ev.kind {
	case "deleted":
		del(t, idx, id, ev.at)
	case "sales":
		updSales(t, idx, id, ev.sold, ev.at)
	case "rating":
		updRating(t, idx, id, ev.rating, ev.reviews, ev.at)
	case "stock":
		var changed []index.VariantStock
		for variant, stock := range ev.variants {
			changed = append(changed, index.VariantStock{ID: variant, Stock: stock})
		}
		if err := idx.UpdateStockWithVariants(context.Background(), id, ev.stock, ev.at, changed); err != nil {
			t.Fatalf("UpdateStockWithVariants %s@%d: %v", id, ev.at, err)
		}
	default:
		doc := stockDoc(id, ev.title, ev.stock, ev.at)
		doc.Price = ev.price
		for variant, stock := range ev.variants {
			doc.SKUs = append(doc.SKUs, sku(variant, stock, "color:den"))
		}
		if ev.kind == "created" {
			doc.CreatedAt = &ev.at
		}
		upsert(t, idx, doc)
	}
}

func drawHistory(rt *rapid.T, variants []string) []listingEvent {
	stock := rapid.Int32Range(0, 3)
	kinds := []string{"created"}
	kinds = append(kinds, rapid.SliceOfN(rapid.SampledFrom([]string{"stock", "updated", "sales", "rating"}), 1, 7).Draw(rt, "kinds")...)
	if rapid.IntRange(0, 4).Draw(rt, "deleted at the end") == 4 {
		kinds = append(kinds, "deleted")
	}
	var history []listingEvent
	for i, kind := range kinds {
		ev := listingEvent{kind: kind, at: int64(i+1) * 100, variants: map[string]int32{}}
		switch kind {
		case "created", "updated":
			ev.title, ev.price = fmt.Sprintf("title %d", i), int64(1000+i)
			ev.stock = stock.Draw(rt, "stock")
			for _, v := range variants {
				ev.variants[v] = stock.Draw(rt, v)
			}
		case "stock":
			ev.stock = stock.Draw(rt, "stock")
			for _, v := range variants {
				if rapid.Bool().Draw(rt, v+" changed") {
					ev.variants[v] = stock.Draw(rt, v)
				}
			}
		case "sales":
			ev.sold = rapid.Int64Range(0, 50).Draw(rt, "sold")
		case "rating":
			ev.rating, ev.reviews = float64(rapid.IntRange(4, 20).Draw(rt, "quarter stars"))/4, rapid.Int64Range(1, 50).Draw(rt, "reviews")
		}
		history = append(history, ev)
	}
	return history
}

func checkDelivery(t *testing.T, variants []string, order func(*rapid.T, []listingEvent) []listingEvent) {
	t.Helper()
	old := flag.Lookup("rapid.checks").Value.String()
	if err := flag.Set("rapid.checks", "40"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = flag.Set("rapid.checks", old) })
	idx, url, name := readyIndex(t)
	n := 0
	rapid.Check(t, func(rt *rapid.T) {
		n++
		id := fmt.Sprintf("l%d", n)
		history := drawHistory(rt, variants)
		delivered := order(rt, history)
		for _, ev := range delivered {
			deliver(t, idx, id, ev)
		}
		if got, want := storedState(t, url, name, id), newestState(history); !reflect.DeepEqual(got, want) {
			rt.Fatalf("after %+v\nstored %+v\nwant   %+v", delivered, got, want)
		}
	})
}

func createdThenAnyOrder(rt *rapid.T, history []listingEvent) []listingEvent {
	repeats := rapid.SliceOfN(rapid.SampledFrom(history), 0, 4).Draw(rt, "repeats")
	rest := rapid.Permutation(slices.Concat(history[1:], repeats)).Draw(rt, "order")
	return append([]listingEvent{history[0]}, rest...)
}

func TestIT_Property_ReorderedEventsEndAtTheNewestValueOfEachField(t *testing.T) {
	checkDelivery(t, nil, createdThenAnyOrder)
}

func TestIT_Property_RedeliveredEventsKeepTheNewestStockOfEveryVariant(t *testing.T) {
	checkDelivery(t, []string{"V1", "V2"}, func(rt *rapid.T, history []listingEvent) []listingEvent {
		var delivered []listingEvent
		for i, ev := range history {
			delivered = append(delivered, ev)
			delivered = append(delivered, rapid.SliceOfN(rapid.SampledFrom(history[:i+1]), 0, 2).Draw(rt, "redelivered")...)
		}
		return delivered
	})
}

func TestIT_Property_ReorderedEventsEndAtTheNewestStockOfEveryVariant(t *testing.T) {
	checkDelivery(t, []string{"V1", "V2"}, createdThenAnyOrder)
}

func TestIT_Stock_LateEventNeverLosesOrRollsBackAVariantStock(t *testing.T) {
	created := listingEvent{kind: "created", at: 100, title: "a", price: 1, stock: 9, variants: map[string]int32{"V1": 5, "V2": 5}}
	for name, history := range map[string][]listingEvent{
		"late event of another variant": {
			created,
			{kind: "stock", at: 200, stock: 9, variants: map[string]int32{"V1": 0}},
			{kind: "stock", at: 300, stock: 9, variants: map[string]int32{"V2": 3}},
		},
		"late listing edit": {
			created,
			{kind: "updated", at: 200, title: "b", price: 2, stock: 9, variants: map[string]int32{"V1": 5, "V2": 5}},
			{kind: "stock", at: 300, stock: 9, variants: map[string]int32{"V1": 0}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			idx, url, index := readyIndex(t)
			for _, i := range []int{0, 2, 1} {
				deliver(t, idx, "l1", history[i])
			}
			if got, want := storedState(t, url, index, "l1"), newestState(history); !reflect.DeepEqual(got, want) {
				t.Fatalf("stored %+v\nwant   %+v", got, want)
			}
		})
	}
}
