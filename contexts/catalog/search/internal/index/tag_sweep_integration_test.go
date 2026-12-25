package index_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/tagsweep"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type titleClassifier struct {
	down   bool
	titles []string
	before func()
}

func (c *titleClassifier) Classify(_ context.Context, l taxonomy.Listing) (taxonomy.Classification, error) {
	if c.before != nil {
		c.before()
	}
	c.titles = append(c.titles, l.Title)
	if c.down {
		return taxonomy.Classification{}, errors.New("ai down")
	}
	out := taxonomy.Classification{
		FacetTags:   []string{"feature:" + strings.ReplaceAll(l.Title, " ", "-")},
		TagLabels:   []string{"feature:" + strings.ReplaceAll(l.Title, " ", "-") + "=" + l.Title},
		VariantTags: map[string][]string{},
	}
	for _, v := range l.Variants {
		out.VariantTags[v.ID] = []string{"capacity:" + v.SkuCode}
		out.SKULabels = append(out.SKULabels, "capacity:"+v.SkuCode+"="+v.SkuCode)
	}
	return out, nil
}

func runTagSweep(t *testing.T, idx tagsweep.Store, c taxonomy.Classifier) string {
	t.Helper()
	var logs bytes.Buffer
	if err := tagsweep.New(idx, c, slog.New(slog.NewTextHandler(&logs, nil))).Sweep(context.Background()); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	return logs.String()
}

func pendingPhone(id, title string, version int64, skus ...index.SkuDoc) index.ListingDoc {
	d := phone(id, version, nil, skus...)
	d.Title = title
	d.TagsPending = true
	return d
}

func skuAttrs(t *testing.T, src map[string]any) map[string][]any {
	t.Helper()
	out := map[string][]any{}
	skus, _ := src["skus"].([]any)
	for _, raw := range skus {
		s := raw.(map[string]any)
		out[s["variant_id"].(string)], _ = s["attrs"].([]any)
	}
	return out
}

func TestIT_TagSweep_ListingIndexedDuringAnOutageGetsItsTags(t *testing.T) {
	idx, url, name := readyIndex(t)
	ctx := context.Background()
	cls := &titleClassifier{down: true}
	handler := events.NewListingEventHandler(idx, nil, cls)
	color := func(slug string) []*listingv1.VariantOption {
		return []*listingv1.VariantOption{{
			Group: listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_COLOR, Choice: &listingv1.VariantOption_Value{Value: slug},
		}}
	}
	payload, err := proto.Marshal(&listingv1.ListingChanged{
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_CREATED,
		Listing: &listingv1.Listing{
			Id: "l1", Title: "phone", Description: "new", SellerId: "s1", CategoryId: "cat-electronics", Price: 100, Stock: 5,
			Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
			Variants: []*listingv1.Variant{
				{Id: "v1", Name: "Đỏ", Sku: "512gb", Price: 100, Stock: 3, Options: color("do")},
				{Id: "v2", Name: "Đen", Sku: "256gb", Price: 90, Stock: 2, Options: color("den")},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	env, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "e1", Type: "platform.listing.v1.ListingChanged", OccurredAt: timestamppb.New(time.Now()), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := handler(ctx, consume.Record{Value: env}); err != nil {
		t.Fatalf("handler: %v", err)
	}
	filters := []map[string]string{{"tag.feature": "phone"}, {"sku.capacity": "512gb", "sku.color": "do"}}
	before := mustSource(t, url, name, "l1")
	for _, f := range filters {
		if before["tags_pending"] != true || ids(srch(t, idx, f))["l1"] {
			t.Fatalf("precondition: want a pending document that %v misses, got %v", f, before)
		}
	}

	if logs := runTagSweep(t, idx, cls); strings.Count(logs, "\n") != 1 || strings.Contains(logs, "phone") {
		t.Errorf("want one log line without listing text, got:\n%s", logs)
	}
	if src := mustSource(t, url, name, "l1"); !reflect.DeepEqual(src, before) {
		t.Fatalf("a sweep during the outage wrote the document: %v", src)
	}

	cls.down = false
	runTagSweep(t, idx, cls)
	after := mustSource(t, url, name, "l1")
	if after["tags_pending"] != false {
		t.Errorf("tags_pending = %v, want false", after["tags_pending"])
	}
	for _, f := range filters {
		if !ids(srch(t, idx, f))["l1"] {
			t.Errorf("%v does not find the listing after the sweep", f)
		}
	}
	if ids(srch(t, idx, map[string]string{"sku.capacity": "256gb", "sku.color": "do"}))["l1"] {
		t.Error("the attributes of two variants were mixed")
	}
	for _, k := range []string{"version", "created_at", "stock", "stock_version", "title", "description", "status", "price"} {
		if before[k] == nil || before[k] != after[k] {
			t.Errorf("%s changed from %v to %v", k, before[k], after[k])
		}
	}
	for i := range 2 {
		was, is := before["skus"].([]any)[i].(map[string]any), after["skus"].([]any)[i].(map[string]any)
		for _, k := range []string{"variant_id", "sku_code", "name", "price", "stock", "is_in_stock", "stock_version"} {
			if was[k] == nil || was[k] != is[k] {
				t.Errorf("variant %d: %s changed from %v to %v", i, k, was[k], is[k])
			}
		}
	}
	left, err := idx.PendingTags(ctx, "", 10)
	if err != nil || len(left) != 0 {
		t.Errorf("still pending after the sweep: %v, %v", left, err)
	}
}

func TestIT_TagSweep_EventBetweenReadAndWriteWins(t *testing.T) {
	idx, url, name := readyIndex(t)
	upsert(t, idx, pendingPhone("l1", "old", 100, sku("v1", 1)))
	cls := &titleClassifier{}
	cls.before = func() {
		cls.before = nil
		upsert(t, idx, pendingPhone("l1", "new", 200, sku("v1", 1)))
	}
	runTagSweep(t, idx, cls)
	src := mustSource(t, url, name, "l1")
	if src["title"] != "new" || src["tags_pending"] != true || src["facet_tags"] != nil {
		t.Fatalf("the sweep wrote tags of the old text: %v", src)
	}
	runTagSweep(t, idx, cls)
	src = mustSource(t, url, name, "l1")
	if want := []any{"feature:new"}; src["tags_pending"] != false || !reflect.DeepEqual(src["facet_tags"], want) {
		t.Errorf("facet_tags = %v, tags_pending = %v, want %v and false", src["facet_tags"], src["tags_pending"], want)
	}
}

func TestIT_TagSweep_StockChangeWins(t *testing.T) {
	idx, url, name := readyIndex(t)
	v1 := sku("v1", 3)
	v1.SkuCode = "512gb"
	upsert(t, idx, pendingPhone("l1", "phone", 100, v1))
	stock := func(n int32, version int64) {
		t.Helper()
		if err := idx.UpdateStockWithVariants(t.Context(), "l1", n, version, []index.VariantStock{{ID: "v1", Stock: n}}); err != nil {
			t.Fatal(err)
		}
	}
	cls := &titleClassifier{}
	cls.before = func() {
		cls.before = nil
		stock(0, 300)
	}
	runTagSweep(t, idx, cls)
	if src := mustSource(t, url, name, "l1"); src["tags_pending"] != true {
		t.Fatalf("the sweep wrote over a stock change: %v", src)
	}
	runTagSweep(t, idx, cls)
	stock(3, 200)
	src := mustSource(t, url, name, "l1")
	if want := map[string][]any{"v1": {"capacity:512gb"}}; !reflect.DeepEqual(skuAttrs(t, src), want) {
		t.Errorf("attrs = %v, want %v", skuAttrs(t, src), want)
	}
	if v := src["skus"].([]any)[0].(map[string]any); v["is_in_stock"] != false || v["stock"] != float64(0) {
		t.Errorf("an older stock event brought the variant back: %v", v)
	}
}

func TestIT_TagSweep_TombstoneStaysATombstone(t *testing.T) {
	idx, url, name := readyIndex(t)
	seedRaw(t, url, name, "gone", `{"id":"gone","status":"deleted","version":5,"tombstoned_at":1,"title":"x","tags_pending":true}`)
	upsert(t, idx, pendingPhone("l1", "phone", 100))
	upsert(t, idx, pendingPhone("l2", "phone", 100))
	cls := &titleClassifier{}
	cls.before = func() {
		cls.before = nil
		del(t, idx, "l1", 200)
		if code, b := osDo(t, http.MethodDelete, url+"/"+name+"/_doc/l2?refresh=true", ""); code != http.StatusOK {
			t.Fatalf("remove l2: %d %s", code, b)
		}
	}
	runTagSweep(t, idx, cls)
	wantTombstone(t, url, name, "l1", 200)
	if src := mustSource(t, url, name, "l1"); src["facet_tags"] != nil || src["tags_pending"] != nil {
		t.Errorf("tombstone got tags: %v", src)
	}
	if src := mustSource(t, url, name, "gone"); src["facet_tags"] != nil || src["status"] != "deleted" {
		t.Errorf("a stored tombstone was swept: %v", src)
	}
	if _, ok := getSource(t, url, name, "l2"); ok {
		t.Error("the sweep recreated a removed document")
	}
	if len(cls.titles) != 2 {
		t.Errorf("classified %d listings, want 2", len(cls.titles))
	}
}
