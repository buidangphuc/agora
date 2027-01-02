package rpc_test

import (
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type sharedListingEvent struct {
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Key     string          `json:"key"`
	Payload json.RawMessage `json:"payload"`
}

func contractListing(status string) store.Listing {
	return store.Listing{
		ID: "L-1", Title: "Rain jacket", Description: "Light and dry", Currency: "VND", Price: 250000, Status: store.ListingStatus(status),
		SellerID: "seller-a", CategoryID: "cat-fashion", BrandCode: "UNIQLO", BrandOther: "Xuong may A", OriginCountry: "VN", WeightGrams: 250, Stock: 5, ImageKeys: []string{"img-1"}, UpdatedAt: modT1, SubmittedAt: modT1,
		Variants: []store.Variant{
			{ID: "V-1", ListingID: "L-1", Name: "Đỏ / L", Options: []store.VariantOption{{Group: "color", Value: "do"}, {Group: "size", Value: "l"}}, SKU: "RJ-R", Price: 250000, Stock: 4, ImageURL: "0f8fad5b-d9cb-469f-a165-70867728950e.png"},
			{ID: "V-2", ListingID: "L-1", Name: "Xanh dương", Options: []store.VariantOption{{Group: "color", Value: "xanh-duong"}}, SKU: "RJ-B", Price: 260000, Stock: 2},
		},
	}
}

func contractWire(status listingv1.ListingStatus) *listingv1.Listing {
	return &listingv1.Listing{
		Id: "L-1", Title: "Rain jacket", Description: "Light and dry", Currency: "VND", Price: 250000, Status: status,
		CategoryId: "cat-fashion", BrandCode: "UNIQLO", BrandOther: "Xuong may A", OriginCountry: "VN", WeightGrams: 250, Stock: 5, ImageKeys: []string{"img-1"},
		Variants: []*listingv1.Variant{
			{Id: "V-1", Options: []*listingv1.VariantOption{listedOption(colorGroup, "do"), listedOption(sizeGroup, "l")}, Sku: "RJ-R", Price: 250000, Stock: 4, ImageUrl: "0f8fad5b-d9cb-469f-a165-70867728950e.png"},
			{Id: "V-2", Options: []*listingv1.VariantOption{listedOption(colorGroup, "xanh-duong")}, Sku: "RJ-B", Price: 260000, Stock: 2},
		},
	}
}

func suspendSeller(t *testing.T, f *mhFixture) error {
	t.Helper()
	at := timestamppb.New(modT1)
	payload, err := proto.Marshal(&identityv1.UserStatusChanged{UserId: "seller-a", Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, ChangedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "E-1", Type: "platform.identity.v1.UserStatusChanged", OccurredAt: at, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return events.NewIdentityConsumer(f.txw, slog.New(slog.DiscardHandler)).Handle(t.Context(), consume.Record{Value: value})
}

func decodeProduced(t *testing.T, row store.OutboxRow) (*eventsv1.EventEnvelope, proto.Message) {
	t.Helper()
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(row.Payload, &env); err != nil {
		t.Fatalf("envelope: %v", err)
	}
	var msg proto.Message = &listingv1.ListingChanged{}
	if env.GetType() == events.ListingStockChangedEventType {
		msg = &listingv1.ListingStockChanged{}
	}
	if err := proto.Unmarshal(env.GetPayload(), msg); err != nil {
		t.Fatalf("payload of %s: %v", env.GetType(), err)
	}
	return &env, msg
}

func fixGeneratedValues(t *testing.T, msg proto.Message, created bool) {
	t.Helper()
	changed, ok := msg.(*listingv1.ListingChanged)
	if !ok {
		return
	}
	l := changed.GetListing()
	if at := l.GetModeration().GetDecidedAt(); at != nil {
		l.Moderation.DecidedAt = timestamppb.New(modT1)
	}
	if !created {
		return
	}
	if l.GetId() == "" || l.GetId() == "L-1" {
		t.Errorf("created listing id = %q, want a new one", l.GetId())
	}
	l.Id = "L-1"
}

func TestListingEventsMatchTheSharedContract(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/listing-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared []sharedListingEvent
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}

	update := func(t *testing.T, f *mhFixture) error {
		_, err := f.h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: contractWire(listingv1.ListingStatus_LISTING_STATUS_PUBLISHED)})
		return err
	}
	moderate := func(d listingv1.ModerationDecision, reason listingv1.ModerationReason) func(*testing.T, *mhFixture) error {
		return func(_ *testing.T, f *mhFixture) error {
			_, err := f.h.ModerateListing(adminCtx(), modReq("L-1", d, reason, "internal note"))
			return err
		}
	}
	reserve := func(variantID string) func(*testing.T, *mhFixture) error {
		return func(_ *testing.T, f *mhFixture) error {
			_, err := f.h.ReserveStock(typedCtx("service-order", "service", "listing.write"),
				&listingv1.ReserveStockRequest{ListingId: "L-1", VariantId: variantID, Quantity: 2, ReservationId: "R-1"})
			return err
		}
	}
	producers := map[string]struct {
		stored string
		act    func(*testing.T, *mhFixture) error
	}{
		"created draft": {"", func(_ *testing.T, f *mhFixture) error {
			_, err := f.h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: contractWire(listingv1.ListingStatus_LISTING_STATUS_DRAFT)})
			return err
		}},
		"submitted for review": {"draft", update},
		"approved":             {"pending_review", moderate(decApprove, 0)},
		"rejected":             {"pending_review", moderate(decReject, listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT)},
		"banned":               {"published", moderate(decBan, listingv1.ModerationReason_MODERATION_REASON_PROHIBITED_ITEM)},
		"held":                 {"published", suspendSeller},
		"deleted": {"published", func(_ *testing.T, f *mhFixture) error {
			_, err := f.h.DeleteListing(ownerCtx(), &listingv1.DeleteListingRequest{Id: "L-1"})
			return err
		}},
		"base stock reserved":    {"published", reserve("")},
		"variant stock reserved": {"published", reserve("V-2")},
	}
	if len(shared) != len(producers) {
		t.Errorf("shared events = %d, want one for each of the %d producers", len(shared), len(producers))
	}
	for _, want := range shared {
		t.Run(want.Name, func(t *testing.T) {
			p, ok := producers[want.Name]
			if !ok {
				t.Fatal("no producer builds this event")
			}
			seed := contractListing(p.stored)
			if p.stored == "" {
				seed.ID = "L-other"
			}
			f := newMHFixture(seed)
			f.repo.WithStockEvents(rpc.NewStockEventBuilder())
			before := time.Now()
			if err := p.act(t, f); err != nil {
				t.Fatalf("produce: %v", err)
			}
			rows := append(f.txw.Rows(), f.repo.StockEventRows()...)
			if len(rows) != 1 {
				t.Fatalf("events = %d, want 1", len(rows))
			}
			env, got := decodeProduced(t, rows[0])
			if env.GetType() != want.Type || env.GetEventId() == "" || env.GetOccurredAt().AsTime().Before(before) {
				t.Errorf("envelope type %q, id %q, time %v; want type %q, an id and the time of the change", env.GetType(), env.GetEventId(), env.GetOccurredAt().AsTime(), want.Type)
			}
			key := rows[0].AggregateID
			if p.stored == "" {
				if id := got.(*listingv1.ListingChanged).GetListing().GetId(); key != id {
					t.Errorf("key = %q, want the listing id %q", key, id)
				}
				key = want.Key
			}
			if key != want.Key {
				t.Errorf("key = %q, want %q", key, want.Key)
			}
			fixGeneratedValues(t, got, p.stored == "")
			wantMsg := got.ProtoReflect().New().Interface()
			if err := protojson.Unmarshal(want.Payload, wantMsg); err != nil {
				t.Fatalf("shared payload: %v", err)
			}
			if !proto.Equal(got, wantMsg) {
				t.Errorf("payload differs from the shared contract\n got %s\nwant %s", protojson.Format(got), protojson.Format(wantMsg))
			}
		})
	}
}
