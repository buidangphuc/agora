package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

// Discriminator types carried in EventEnvelope.Type
const (
	listingChangedType         = "platform.listing.v1.ListingChanged"
	listingBaseInfoChangedType = "platform.listing.v1.ListingBaseInfoChanged"
	listingPricingChangedType  = "platform.listing.v1.ListingPricingChanged"
	listingStockChangedType    = "platform.listing.v1.ListingStockChanged"
	listingStatusChangedType   = "platform.listing.v1.ListingStatusChanged"
)

// NewListingEventHandler is ListingEventHandlerWithEmbedder plus the tag classifier
// (add-tag-classifier-filter-enrichment): create/update events carry the
// listing's canonical SPU tags and per-variant attributes into the read-model, and a
// base-info event refreshes the SPU tags. A nil classifier skips classification. A
// classifier error never fails the ingestion (like the embedder): the document is
// written with tags_pending and keeps the tags it already had.
func NewListingEventHandler(idx index.Index, embedder retrieval.EmbedClient, classifier taxonomy.Classifier) func(context.Context, consume.Record) error {
	p := &listingProjector{idx: idx, embedder: embedder, classifier: classifier}
	return p.handle
}

type listingProjector struct {
	idx        index.Index
	embedder   retrieval.EmbedClient
	classifier taxonomy.Classifier
}

func (p *listingProjector) handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return consume.Permanent(fmt.Errorf("unmarshal envelope: %w", err))
	}
	switch env.GetType() {
	case listingChangedType:
		return p.listingChanged(ctx, &env)
	case listingBaseInfoChangedType:
		return p.baseInfoChanged(ctx, &env)
	case listingPricingChangedType:
		return p.pricingChanged(ctx, &env)
	case listingStockChangedType:
		return p.stockChanged(ctx, &env)
	case listingStatusChangedType:
		return p.statusChanged(ctx, &env)
	default:
		return nil // not ours; ignore
	}
}

func (p *listingProjector) listingChanged(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var changed listingv1.ListingChanged
	if err := decodePayload(env, &changed); err != nil {
		return err
	}
	l, version := changed.GetListing(), envVersion(env)
	if l.GetId() == "" {
		return errNoListingID()
	}
	if changed.GetChangeType() == listingv1.ChangeType_CHANGE_TYPE_DELETED {
		return p.idx.Delete(ctx, l.GetId(), version)
	}
	doc := toDoc(l, version)
	doc.SKUs = skuDocs(ctx, l)
	classifyDoc(ctx, p.classifier, l, &doc)
	// D7: the creation time is the CREATED envelope's occurred_at; the
	// index keeps the earliest, so UPDATED events never touch it.
	if changed.GetChangeType() == listingv1.ChangeType_CHANGE_TYPE_CREATED && env.GetOccurredAt() != nil {
		ms := env.GetOccurredAt().AsTime().UnixMilli()
		doc.CreatedAt = &ms
	}
	if vec, tried := p.embedText(ctx, l.GetTitle(), l.GetDescription()); tried {
		doc.Embedding = vec
		doc.VectorPending = vec == nil
	}
	return p.idx.Upsert(ctx, doc)
}

func (p *listingProjector) baseInfoChanged(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var base listingv1.ListingBaseInfoChanged
	if err := decodePayload(env, &base); err != nil {
		return err
	}
	version := envVersion(env)
	if base.GetListingId() == "" {
		return errNoListingID()
	}
	if base.GetChangeType() == listingv1.ChangeType_CHANGE_TYPE_DELETED {
		return p.idx.Delete(ctx, base.GetListingId(), version)
	}
	fields := map[string]interface{}{
		"id":          base.GetListingId(),
		"title":       base.GetTitle(),
		"description": base.GetDescription(),
		"category_id": base.GetCategoryId(),
		"seller_id":   base.GetSellerId(),
		"status":      statusString(base.GetStatus()),
		"version":     version,
	}
	classifyFields(ctx, p.classifier, &base, fields)
	if vec, tried := p.embedText(ctx, base.GetTitle(), base.GetDescription()); tried {
		if vec != nil {
			fields["embedding"] = vec
		}
		fields["vector_pending"] = vec == nil
	}
	return p.idx.PartialUpdate(ctx, base.GetListingId(), fields)
}

func (p *listingProjector) pricingChanged(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var pricing listingv1.ListingPricingChanged
	if err := decodePayload(env, &pricing); err != nil {
		return err
	}
	if pricing.GetListingId() == "" {
		return errNoListingID()
	}
	effectivePrice := pricing.GetOriginalPrice()
	if pricing.GetIsOnSale() && pricing.GetPromotionalPrice() > 0 {
		effectivePrice = pricing.GetPromotionalPrice()
	}
	// Partial update price field in OpenSearch without re-indexing text
	return p.idx.PartialUpdate(ctx, pricing.GetListingId(), map[string]interface{}{
		"price":    effectivePrice,
		"currency": pricing.GetCurrency(),
		"version":  envVersion(env),
	})
}

func (p *listingProjector) stockChanged(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var sc listingv1.ListingStockChanged
	if err := decodePayload(env, &sc); err != nil {
		return err
	}
	version := envVersion(env)
	// A malformed stock event is an error, never a silent ack: it is
	// permanent, so consume parks it on the DLQ at once. Variants only refresh the nested skus' stock (below).
	if sc.GetListingId() == "" {
		return consume.Permanent(errors.New("ListingStockChanged has no listing id"))
	}
	if sc.GetStock() < 0 {
		return consume.Permanent(fmt.Errorf("ListingStockChanged %q: negative stock %d", sc.GetListingId(), sc.GetStock()))
	}
	if version <= 0 {
		return consume.Permanent(fmt.Errorf("ListingStockChanged %q: missing occurred_at", sc.GetListingId()))
	}
	// Variant stock keeps the nested skus' is_in_stock current (a sold-out
	// variant must stop matching sku.* filters), each under its own stock_version.
	if vu, ok := p.idx.(index.VariantStockUpdater); ok && len(sc.GetVariants()) > 0 {
		vs := make([]index.VariantStock, 0, len(sc.GetVariants()))
		for _, v := range sc.GetVariants() {
			vs = append(vs, index.VariantStock{ID: v.GetId(), Stock: max(v.GetStock(), 0)})
		}
		return vu.UpdateStockWithVariants(ctx, sc.GetListingId(), sc.GetStock(), version, vs)
	}
	return p.idx.UpdateStock(ctx, sc.GetListingId(), sc.GetStock(), version)
}

func (p *listingProjector) statusChanged(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var st listingv1.ListingStatusChanged
	if err := decodePayload(env, &st); err != nil {
		return err
	}
	version := envVersion(env)
	if st.GetListingId() == "" {
		return errNoListingID()
	}
	if st.GetStatus() == listingv1.ListingStatus_LISTING_STATUS_REJECTED {
		return p.idx.Delete(ctx, st.GetListingId(), version)
	}
	return p.idx.PartialUpdate(ctx, st.GetListingId(), map[string]interface{}{
		"status":  statusString(st.GetStatus()),
		"version": version,
	})
}

func decodePayload(env *eventsv1.EventEnvelope, msg proto.Message) error {
	if err := proto.Unmarshal(env.GetPayload(), msg); err != nil {
		return consume.Permanent(fmt.Errorf("unmarshal %s: %w", msg.ProtoReflect().Descriptor().Name(), err))
	}
	return nil
}

func errNoListingID() error {
	return consume.Permanent(errors.New("event has no listing id"))
}

func (p *listingProjector) embedText(ctx context.Context, title, description string) (vec []float32, tried bool) {
	text := index.EmbedText(title, description)
	if p.embedder == nil || text == "" {
		return nil, false
	}
	vec, err := p.embedder.Embed(ctx, text)
	if err != nil || len(vec) == 0 {
		return nil, true
	}
	return vec, true
}

func classifyFields(ctx context.Context, c taxonomy.Classifier, base *listingv1.ListingBaseInfoChanged, fields map[string]interface{}) {
	if c == nil {
		return
	}
	res, err := c.Classify(ctx, taxonomy.Listing{
		Title: base.GetTitle(), Description: base.GetDescription(), CategoryID: base.GetCategoryId(),
	})
	if err != nil {
		slog.WarnContext(ctx, "taxonomy classify failed, tags_pending", "listing_id", base.GetListingId(), "error", err)
		fields["tags_pending"] = true
		return
	}
	fields["facet_tags"] = nonNil(res.FacetTags)
	fields["tag_labels"] = nonNil(res.TagLabels)
	fields["tags_pending"] = false
}

// classifyDoc adds the classifier's tags to the doc and its nested SKUs; on
// error it only sets TagsPending so the write guard keeps the stored tags.
func classifyDoc(ctx context.Context, c taxonomy.Classifier, l *listingv1.Listing, doc *index.ListingDoc) {
	if c == nil {
		return
	}
	in := taxonomy.Listing{Title: l.GetTitle(), Description: l.GetDescription(), CategoryID: l.GetCategoryId()}
	for _, v := range l.GetVariants() {
		in.Variants = append(in.Variants, taxonomy.Variant{
			ID: v.GetId(), Name: v.GetName(), SkuCode: v.GetSku(), Price: v.GetPrice(), Stock: v.GetStock(),
		})
	}
	res, err := c.Classify(ctx, in)
	if err != nil {
		slog.WarnContext(ctx, "taxonomy classify failed, tags_pending", "listing_id", l.GetId(), "error", err)
		doc.TagsPending = true
		return
	}
	doc.FacetTags = res.FacetTags
	doc.TagLabels = res.TagLabels
	doc.SKULabels = res.SKULabels
	for i := range doc.SKUs {
		s := &doc.SKUs[i]
		s.Attrs = append(s.Attrs, res.VariantTags[s.VariantID]...)
		slices.Sort(s.Attrs)
	}
}

func skuDocs(ctx context.Context, l *listingv1.Listing) []index.SkuDoc {
	var out []index.SkuDoc
	for _, v := range l.GetVariants() {
		out = append(out, index.SkuDoc{
			VariantID: v.GetId(), SkuCode: v.GetSku(), Name: v.GetName(), Price: v.GetPrice(),
			Stock: v.GetStock(), InStock: v.GetStock() > 0, Attrs: optionAttrs(ctx, l.GetId(), v),
		})
	}
	return out
}

func optionAttrs(ctx context.Context, listingID string, v *listingv1.Variant) []string {
	attrs := []string{}
	for _, o := range v.GetOptions() {
		if _, listed := o.GetChoice().(*listingv1.VariantOption_Value); !listed {
			continue
		}
		group := variantoptions.GroupID(o.GetGroup())
		if _, known := variantoptions.List().Label(group, o.GetValue()); !known {
			slog.WarnContext(ctx, "unknown variant option left out", "listing_id", listingID, "group", o.GetGroup().String(), "value", o.GetValue())
			continue
		}
		attrs = append(attrs, index.AttrKey(group, o.GetValue()))
	}
	slices.Sort(attrs)
	return attrs
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// toDoc maps a proto Listing to the indexed document, stamping the read-model
// version (AD2) so the index can reject out-of-order writes.
func toDoc(l *listingv1.Listing, version int64) index.ListingDoc {
	stock := l.GetStock()
	return index.ListingDoc{
		Stock:       &stock,
		ID:          l.GetId(),
		Title:       l.GetTitle(),
		Description: l.GetDescription(),
		Status:      statusString(l.GetStatus()),
		Currency:    l.GetCurrency(),
		Price:       l.GetPrice(),
		CategoryID:  l.GetCategoryId(),
		SellerID:    l.GetSellerId(),
		Version:     version,
	}
}

// envVersion derives the monotonic read-model version from the envelope's
// occurred_at (nanoseconds). Returns 0 when the timestamp is absent, which
// disables the version guard for that write.
func envVersion(env *eventsv1.EventEnvelope) int64 {
	ts := env.GetOccurredAt()
	if ts == nil {
		return 0
	}
	return ts.AsTime().UnixNano()
}

func statusString(s listingv1.ListingStatus) string {
	switch s {
	case listingv1.ListingStatus_LISTING_STATUS_DRAFT:
		return "draft"
	case listingv1.ListingStatus_LISTING_STATUS_PUBLISHED:
		return "published"
	case listingv1.ListingStatus_LISTING_STATUS_REJECTED:
		return "rejected"
	default:
		return "unspecified"
	}
}
