package events

import (
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const listingStockChangedEventType = "platform.listing.v1.ListingStockChanged"

// StockFactsFromEnvelope decodes one listing.events record into stock facts.
func StockFactsFromEnvelope(value []byte) ([]*warehouse.StockFactRecord, bool, error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return nil, false, fmt.Errorf("unmarshal envelope: %w", err)
	}
	var (
		listingID string
		stock     int32
		variants  []*listingv1.Variant
		full      bool
	)
	switch env.GetType() {
	case listingStockChangedEventType:
		var sc listingv1.ListingStockChanged
		if err := proto.Unmarshal(env.GetPayload(), &sc); err != nil {
			return nil, false, fmt.Errorf("unmarshal ListingStockChanged: %w", err)
		}
		if sc.GetListingId() == "" {
			return nil, false, errors.New("ListingStockChanged without a listing id")
		}
		listingID, stock, variants = sc.GetListingId(), sc.GetStock(), sc.GetVariants()
	case ListingChangedEventType:
		var lc listingv1.ListingChanged
		if err := proto.Unmarshal(env.GetPayload(), &lc); err != nil {
			return nil, false, fmt.Errorf("unmarshal ListingChanged: %w", err)
		}
		l := lc.GetListing()
		if l.GetId() == "" || lc.GetChangeType() == listingv1.ChangeType_CHANGE_TYPE_DELETED {
			return nil, true, nil
		}
		listingID, stock, variants, full = l.GetId(), l.GetStock(), l.GetVariants(), true
	default:
		return nil, false, nil
	}
	if env.GetEventId() == "" {
		return nil, false, errors.New("stock event without an event id")
	}
	occurredAt := time.Now().UTC()
	if env.GetOccurredAt() != nil {
		occurredAt = env.GetOccurredAt().AsTime().UTC()
	}
	if stock < 0 {
		return nil, false, fmt.Errorf("negative stock %d", stock)
	}
	fact := func(variantID string, n int32) *warehouse.StockFactRecord {
		return &warehouse.StockFactRecord{
			EventID: env.GetEventId() + "/" + variantID, ListingID: listingID, VariantID: variantID,
			Stock: n, FullListing: full, OccurredAt: occurredAt,
		}
	}
	if len(variants) == 0 {
		return []*warehouse.StockFactRecord{fact("", stock)}, true, nil
	}
	facts := make([]*warehouse.StockFactRecord, len(variants))
	for i, v := range variants {
		if v.GetStock() < 0 {
			return nil, false, fmt.Errorf("negative variant stock %d", v.GetStock())
		}
		facts[i] = fact(v.GetId(), v.GetStock())
	}
	return facts, true, nil
}
