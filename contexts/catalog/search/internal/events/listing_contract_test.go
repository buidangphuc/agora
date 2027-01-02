package events_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type variantClassifier struct{}

func (variantClassifier) Classify(context.Context, taxonomy.Listing) (taxonomy.Classification, error) {
	return taxonomy.Classification{VariantTags: map[string][]string{"V-2": {"capacity:512gb"}}}, nil
}

func indexListingEvent(t *testing.T, at time.Time, typ, key string, payload proto.Message) []string {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "E-1", Type: typ, OccurredAt: timestamppb.New(at), Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	idx := &tapeIndex{}
	handle := events.NewListingEventHandler(tapeVariantIndex{idx}, nil, variantClassifier{})
	if err := handle(t.Context(), consume.Record{Key: []byte(key), Value: value}); err != nil {
		t.Fatalf("handle: %v", err)
	}
	return idx.calls
}

func TestSharedListingEventsReachTheRightDocument(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/listing-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared []struct {
		Name, Type, Key string
		Payload         json.RawMessage
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}

	at := time.Unix(1700000000, 0)
	const version = "1700000000000000000"
	upsert := func(status, created string) string {
		return `upsert {"id":"L-1","title":"Rain jacket","description":"Light and dry","status":"` + status +
			`","currency":"VND","price":250000,"category_id":"cat-fashion","seller_id":"seller-a","brand_code":"UNIQLO","origin_country":"VN","version":` + version + `,"stock":5` + created +
			`,"skus":[{"variant_id":"V-1","sku_code":"RJ-R","name":"Đỏ / L","price":250000,"stock":4,"is_in_stock":true,"attrs":["color:do","size:l"]},` +
			`{"variant_id":"V-2","sku_code":"RJ-B","name":"Xanh dương","price":260000,"stock":2,"is_in_stock":true,"attrs":["capacity:512gb","color:xanh-duong"]}]}`
	}
	want := map[string]string{
		"created draft":          upsert("draft", `,"created_at":1700000000000`),
		"submitted for review":   upsert("pending_review", ""),
		"approved":               upsert("published", ""),
		"rejected":               upsert("rejected", ""),
		"banned":                 upsert("banned", ""),
		"held":                   upsert("held", ""),
		"deleted":                `delete "L-1" ` + version,
		"base stock reserved":    `stock "L-1" 3 ` + version,
		"variant stock reserved": `stock+variants "L-1" 5 ` + version + ` [{"id":"V-2","stock":0}]`,
	}
	if len(shared) != len(want) {
		t.Errorf("shared events = %d, want %d", len(shared), len(want))
	}
	for _, ev := range shared {
		t.Run(ev.Name, func(t *testing.T) {
			var msg proto.Message = &listingv1.ListingChanged{}
			if ev.Type == "platform.listing.v1.ListingStockChanged" {
				msg = &listingv1.ListingStockChanged{}
			}
			if err := protojson.Unmarshal(ev.Payload, msg); err != nil {
				t.Fatalf("shared payload: %v", err)
			}
			if got := indexListingEvent(t, at, ev.Type, ev.Key, msg); !slices.Equal(got, []string{want[ev.Name]}) {
				t.Errorf("index calls\n got %q\nwant %q", got, want[ev.Name])
			}
		})
	}
}

func TestAListingWithoutABrandIsIndexedWithoutOne(t *testing.T) {
	calls := indexListingEvent(t, time.Unix(1700000000, 0), "platform.listing.v1.ListingChanged", "L-1", &listingv1.ListingChanged{
		Listing: &listingv1.Listing{Id: "L-1"}, ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	})
	if len(calls) != 1 || strings.Contains(calls[0], "brand_code") || strings.Contains(calls[0], "origin_country") {
		t.Fatalf("index calls = %q, want one upsert without brand and origin", calls)
	}
}

func TestOnlyAPublishedListingIsIndexedAsPublished(t *testing.T) {
	for number, name := range listingv1.ListingStatus_name {
		t.Run(name, func(t *testing.T) {
			status := listingv1.ListingStatus(number)
			calls := indexListingEvent(t, time.Unix(1700000000, 0), "platform.listing.v1.ListingChanged", "L-1", &listingv1.ListingChanged{
				Listing: &listingv1.Listing{Id: "L-1", Status: status}, ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
			})
			if len(calls) != 1 {
				t.Fatalf("index calls = %q, want one upsert", calls)
			}
			var doc struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal([]byte(calls[0][len("upsert "):]), &doc); err != nil {
				t.Fatal(err)
			}
			if (doc.Status == "published") != (status == listingv1.ListingStatus_LISTING_STATUS_PUBLISHED) {
				t.Errorf("indexed status = %q", doc.Status)
			}
		})
	}
}
