package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type tapeIndex struct {
	index.Index
	calls []string
	err   error
}

func (f *tapeIndex) note(name string, args ...any) error {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			return err
		}
		parts = append(parts, string(b))
	}
	f.calls = append(f.calls, name+" "+strings.Join(parts, " "))
	return f.err
}

func (f *tapeIndex) Upsert(_ context.Context, doc index.ListingDoc) error {
	return f.note("upsert", doc)
}

func (f *tapeIndex) PartialUpdate(_ context.Context, id string, fields map[string]interface{}) error {
	return f.note("partial", id, fields)
}

func (f *tapeIndex) Delete(_ context.Context, id string, version int64) error {
	return f.note("delete", id, version)
}

func (f *tapeIndex) UpdateStock(_ context.Context, id string, stock int32, version int64) error {
	return f.note("stock", id, stock, version)
}

type tapeVariantIndex struct{ *tapeIndex }

func (f tapeVariantIndex) UpdateStockWithVariants(_ context.Context, id string, stock int32, version int64, variants []index.VariantStock) error {
	return f.note("stock+variants", id, stock, version, variants)
}

type tapeEmbed struct {
	vec   []float32
	err   error
	calls []string
}

func (f *tapeEmbed) Embed(_ context.Context, text string) ([]float32, error) {
	f.calls = append(f.calls, text)
	return f.vec, f.err
}

func (f *tapeEmbed) EmbedBatch(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("not used")
}

func TestListingEventTape(t *testing.T) {
	const (
		prefix  = "platform.listing.v1."
		changed = prefix + "ListingChanged"
		base    = prefix + "ListingBaseInfoChanged"
		pricing = prefix + "ListingPricingChanged"
		stock   = prefix + "ListingStockChanged"
		status  = prefix + "ListingStatusChanged"
	)
	at := time.Unix(1700000000, 0)
	const version = "1700000000000000000"
	listing := &listingv1.Listing{
		Id: "l1", Title: " Shoe ", Description: "red ", Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
		Currency: "VND", Price: 10, CategoryId: "c1", SellerId: "s1", Stock: 4,
		Variants: []*listingv1.Variant{{Id: "v1", Name: "Red", Sku: "SKU", Price: 11, Stock: 2}},
	}
	listingEvent := func(ct listingv1.ChangeType) *listingv1.ListingChanged {
		return &listingv1.ListingChanged{Listing: listing, ChangeType: ct}
	}
	baseEvent := func(ct listingv1.ChangeType) *listingv1.ListingBaseInfoChanged {
		return &listingv1.ListingBaseInfoChanged{
			ListingId: "l1", Title: "Shoe", Description: "red", CategoryId: "c1", SellerId: "s1",
			Status: listingv1.ListingStatus_LISTING_STATUS_DRAFT, ChangeType: ct,
		}
	}
	created, updated, deleted := listingv1.ChangeType_CHANGE_TYPE_CREATED, listingv1.ChangeType_CHANGE_TYPE_UPDATED, listingv1.ChangeType_CHANGE_TYPE_DELETED
	const (
		docHead  = `upsert {"id":"l1","title":" Shoe ","description":"red ","status":"published","currency":"VND","price":10,"category_id":"c1","seller_id":"s1","version":` + version + `,"stock":4`
		docSkus  = `,"skus":[{"variant_id":"v1","sku_code":"SKU","name":"Red","price":11,"stock":2,"is_in_stock":true,"attrs":[]}]`
		docTags  = `,"facet_tags":["t:1"],"tag_labels":["t:1=T"],"skus":[{"variant_id":"v1","sku_code":"SKU","name":"Red","price":11,"stock":2,"is_in_stock":true,"attrs":["t:2"]}],"sku_labels":["t:2=C"]`
		baseHead = `partial "l1" {"category_id":"c1","description":"red",`
		baseTail = `"id":"l1","seller_id":"s1","status":"draft",`
	)
	down := errors.New("down")
	tags := taxonomy.Classification{FacetTags: []string{"t:1"}, TagLabels: []string{"t:1=T"}, VariantTags: map[string][]string{"v1": {"t:2"}}, SKULabels: []string{"t:2=C"}}

	cases := []struct {
		name         string
		typ          string
		msg          proto.Message
		noTime       bool
		noEmbed      bool
		noClassifier bool
		plainIndex   bool
		embedVec     []float32
		embedErr     error
		classifyErr  error
		tags         *taxonomy.Classification
		indexErr     error
		want         string
		wantErr      string
		permanent    bool
		wantEmbed    string
		wantClassify string
	}{
		{
			name: "created listing", typ: changed, msg: listingEvent(created),
			want:      docHead + `,"created_at":1700000000000,"embedding":[1,2]` + docTags + `}`,
			wantEmbed: "Shoe  red", wantClassify: "{ Shoe  red  c1 [{v1 Red SKU 11 2}]}",
		},
		{
			name: "updated listing", typ: changed, msg: listingEvent(updated),
			want:      docHead + `,"embedding":[1,2]` + docTags + `}`,
			wantEmbed: "Shoe  red", wantClassify: "{ Shoe  red  c1 [{v1 Red SKU 11 2}]}",
		},
		{
			name: "listing with enrichment down", typ: changed, msg: listingEvent(updated), embedErr: down, classifyErr: down,
			want:      docHead + `,"vector_pending":true` + docSkus + `,"tags_pending":true}`,
			wantEmbed: "Shoe  red", wantClassify: "{ Shoe  red  c1 [{v1 Red SKU 11 2}]}",
		},
		{
			name: "listing with an empty vector", typ: changed, msg: listingEvent(updated), embedVec: []float32{}, noClassifier: true,
			want: docHead + `,"vector_pending":true` + docSkus + `}`, wantEmbed: "Shoe  red",
		},
		{
			name: "listing without enrichment clients", typ: changed, msg: listingEvent(updated), noEmbed: true, noClassifier: true,
			want: docHead + docSkus + `}`,
		},
		{
			name: "created listing without text or time", typ: changed, noTime: true, noClassifier: true,
			msg:  &listingv1.ListingChanged{Listing: &listingv1.Listing{Id: "l1"}, ChangeType: created},
			want: `upsert {"id":"l1","title":"","description":"","status":"unspecified","currency":"","price":0,"category_id":"","seller_id":"","version":0,"stock":0}`,
		},
		{name: "deleted listing", typ: changed, msg: listingEvent(deleted), want: `delete "l1" ` + version},
		{name: "listing missing", typ: changed, msg: &listingv1.ListingChanged{}, wantErr: "event has no listing id", permanent: true},
		{
			name: "listing without id", typ: changed, wantErr: "event has no listing id", permanent: true,
			msg: &listingv1.ListingChanged{Listing: &listingv1.Listing{Title: "x"}, ChangeType: deleted},
		},
		{
			name: "index failure on delete is retried", typ: changed, msg: listingEvent(deleted), indexErr: down,
			want: `delete "l1" ` + version, wantErr: "down",
		},
		{
			name: "base info", typ: base, msg: baseEvent(updated),
			want:      baseHead + `"embedding":[1,2],"facet_tags":["t:1"],` + baseTail + `"tag_labels":["t:1=T"],"tags_pending":false,"title":"Shoe","vector_pending":false,"version":` + version + `}`,
			wantEmbed: "Shoe red", wantClassify: "{Shoe red c1 []}",
		},
		{
			name: "base info with no tags writes an empty list", typ: base, msg: baseEvent(updated), noEmbed: true, tags: &taxonomy.Classification{},
			want:         baseHead + `"facet_tags":[],` + baseTail + `"tag_labels":[],"tags_pending":false,"title":"Shoe","version":` + version + `}`,
			wantClassify: "{Shoe red c1 []}",
		},
		{
			name: "base info with enrichment down", typ: base, msg: baseEvent(created), embedErr: down, classifyErr: down,
			want:      baseHead + baseTail + `"tags_pending":true,"title":"Shoe","vector_pending":true,"version":` + version + `}`,
			wantEmbed: "Shoe red", wantClassify: "{Shoe red c1 []}",
		},
		{
			name: "base info without enrichment clients", typ: base, msg: baseEvent(updated), noEmbed: true, noClassifier: true,
			want: baseHead + baseTail + `"title":"Shoe","version":` + version + `}`,
		},
		{name: "deleted base info", typ: base, msg: baseEvent(deleted), want: `delete "l1" ` + version},
		{name: "base info without id", typ: base, msg: &listingv1.ListingBaseInfoChanged{}, wantErr: "event has no listing id", permanent: true},
		{
			name: "price on sale", typ: pricing, want: `partial "l1" {"currency":"VND","price":7,"version":` + version + `}`,
			msg: &listingv1.ListingPricingChanged{ListingId: "l1", OriginalPrice: 10, PromotionalPrice: 7, IsOnSale: true, Currency: "VND"},
		},
		{
			name: "price not on sale", typ: pricing, want: `partial "l1" {"currency":"VND","price":10,"version":` + version + `}`,
			msg: &listingv1.ListingPricingChanged{ListingId: "l1", OriginalPrice: 10, PromotionalPrice: 7, Currency: "VND"},
		},
		{
			name: "sale without a promotional price", typ: pricing, want: `partial "l1" {"currency":"","price":10,"version":` + version + `}`,
			msg: &listingv1.ListingPricingChanged{ListingId: "l1", OriginalPrice: 10, IsOnSale: true},
		},
		{name: "price without id", typ: pricing, msg: &listingv1.ListingPricingChanged{}, wantErr: "event has no listing id", permanent: true},
		{
			name: "stock with variants", typ: stock, want: `stock+variants "l1" 3 ` + version + ` [{"id":"v1","stock":0},{"id":"v2","stock":3}]`,
			msg: &listingv1.ListingStockChanged{ListingId: "l1", Stock: 3, Variants: []*listingv1.Variant{{Id: "v1", Stock: -2}, {Id: "v2", Stock: 3}}},
		},
		{
			name: "stock with variants on a plain index", typ: stock, plainIndex: true, want: `stock "l1" 3 ` + version,
			msg: &listingv1.ListingStockChanged{ListingId: "l1", Stock: 3, Variants: []*listingv1.Variant{{Id: "v1", Stock: 3}}},
		},
		{
			name: "stock index failure is retried", typ: stock, indexErr: down, want: `stock "l1" 3 ` + version, wantErr: "down",
			msg: &listingv1.ListingStockChanged{ListingId: "l1", Stock: 3},
		},
		{
			name: "stock without id is reported before a negative value", typ: stock, msg: &listingv1.ListingStockChanged{Stock: -1},
			wantErr: "ListingStockChanged has no listing id", permanent: true,
		},
		{
			name: "negative stock is reported before a missing time", typ: stock, noTime: true, msg: &listingv1.ListingStockChanged{ListingId: "l1", Stock: -1},
			wantErr: `ListingStockChanged "l1": negative stock -1`, permanent: true,
		},
		{
			name: "stock without time", typ: stock, noTime: true, msg: &listingv1.ListingStockChanged{ListingId: "l1", Stock: 1},
			wantErr: `ListingStockChanged "l1": missing occurred_at`, permanent: true,
		},
		{
			name: "status published", typ: status, want: `partial "l1" {"status":"published","version":` + version + `}`,
			msg: &listingv1.ListingStatusChanged{ListingId: "l1", Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED},
		},
		{
			name: "status rejected", typ: status, want: `delete "l1" ` + version,
			msg: &listingv1.ListingStatusChanged{ListingId: "l1", Status: listingv1.ListingStatus_LISTING_STATUS_REJECTED},
		},
		{name: "status without id", typ: status, msg: &listingv1.ListingStatusChanged{}, wantErr: "event has no listing id", permanent: true},
		{name: "unknown type", typ: prefix + "Other", msg: listingEvent(created)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rtape := &tapeIndex{err: c.indexErr}
			var idx index.Index = tapeVariantIndex{rtape}
			if c.plainIndex {
				idx = rtape
			}
			embedVec := c.embedVec
			if embedVec == nil && c.embedErr == nil {
				embedVec = []float32{1, 2}
			}
			emb := &tapeEmbed{vec: embedVec, err: c.embedErr}
			var embedder retrieval.EmbedClient
			if !c.noEmbed {
				embedder = emb
			}
			result := tags
			if c.tags != nil {
				result = *c.tags
			}
			cls := &taxonomy.MockClassifier{Result: result, Err: c.classifyErr}
			var classifier taxonomy.Classifier
			if !c.noClassifier {
				classifier = cls
			}
			when := at
			if c.noTime {
				when = time.Time{}
			}

			err := events.NewListingEventHandler(idx, embedder, classifier)(context.Background(), rec(envelopeAt(t, c.typ, c.msg, when)))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.wantErr || isPermanent(err) != c.permanent {
				t.Errorf("err = %q permanent=%v, want %q permanent=%v", got, isPermanent(err), c.wantErr, c.permanent)
			}
			if g := strings.Join(rtape.calls, "; "); g != c.want {
				t.Errorf("index calls\n got %s\nwant %s", g, c.want)
			}
			if g := strings.Join(emb.calls, "; "); g != c.wantEmbed {
				t.Errorf("embed calls = %q, want %q", g, c.wantEmbed)
			}
			classifyCalls := ""
			for _, call := range cls.Calls {
				classifyCalls += fmt.Sprint(call)
			}
			if classifyCalls != c.wantClassify {
				t.Errorf("classify calls = %q, want %q", classifyCalls, c.wantClassify)
			}
		})
	}

	for _, typ := range []string{changed, base, pricing, stock, status} {
		t.Run("undecodable "+typ, func(t *testing.T) {
			value, err := proto.Marshal(&eventsv1.EventEnvelope{Type: typ, Payload: []byte{0xff, 0xff, 0xff}})
			if err != nil {
				t.Fatal(err)
			}
			idx := &tapeIndex{}
			err = events.NewListingEventHandler(idx, nil, nil)(context.Background(), rec(value))
			if want := "unmarshal " + strings.TrimPrefix(typ, prefix) + ": "; err == nil || !strings.HasPrefix(err.Error(), want) || !isPermanent(err) {
				t.Errorf("err = %v, want a permanent error starting with %q", err, want)
			}
			if len(idx.calls) != 0 {
				t.Errorf("index calls = %v", idx.calls)
			}
		})
	}
	t.Run("undecodable envelope", func(t *testing.T) {
		err := events.NewListingEventHandler(&tapeIndex{}, nil, nil)(context.Background(), rec([]byte{0xff, 0xff, 0xff}))
		if err == nil || !strings.HasPrefix(err.Error(), "unmarshal envelope: ") || !isPermanent(err) {
			t.Errorf("err = %v", err)
		}
	})
}
