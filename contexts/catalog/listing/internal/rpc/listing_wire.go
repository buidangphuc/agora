package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// fromWire maps a generated protobuf Listing to the domain value.
func fromWire(l *listingv1.Listing) store.Listing {
	variants := make([]store.Variant, 0, len(l.GetVariants()))
	for _, v := range l.GetVariants() {
		variants = append(variants, store.Variant{
			ID:        v.GetId(),
			ListingID: l.GetId(),
			Name:      v.GetName(),
			SKU:       v.GetSku(),
			Price:     v.GetPrice(),
			Stock:     v.GetStock(),
			ImageURL:  v.GetImageUrl(),
			Options:   variantOptions(v.GetOptions()),
		})
	}
	return store.Listing{
		ID:          l.GetId(),
		Title:       l.GetTitle(),
		Description: l.GetDescription(),
		Price:       l.GetPrice(),
		Currency:    l.GetCurrency(),
		Status:      store.ListingStatus(enumtext.Of(l.GetStatus())),
		SellerID:    l.GetSellerId(),
		ImageKeys:   l.GetImageKeys(),
		CategoryID:  l.GetCategoryId(),
		Stock:       l.GetStock(),
		Variants:    variants,

		BrandCode:     l.GetBrandCode(),
		BrandOther:    l.GetBrandOther(),
		OriginCountry: l.GetOriginCountry(),
		WeightGrams:   l.GetWeightGrams(),
	}
}

func variantOptions(sent []*listingv1.VariantOption) []store.VariantOption {
	out := make([]store.VariantOption, 0, len(sent))
	for _, o := range sent {
		out = append(out, store.VariantOption{Group: variantoptions.GroupID(o.GetGroup()), Value: o.GetValue(), CustomText: o.GetCustomText()})
	}
	return out
}

// toWire maps a domain Listing to the generated protobuf message.
func toWire(l store.Listing) *listingv1.Listing {
	variants := make([]*listingv1.Variant, 0, len(l.Variants))
	for _, v := range l.Variants {
		variants = append(variants, &listingv1.Variant{
			Id:        v.ID,
			ListingId: v.ListingID,
			Name:      v.Name,
			Sku:       v.SKU,
			Price:     v.Price,
			Stock:     v.Stock,
			ImageUrl:  v.ImageURL,
			Options:   events.VariantOptionsWire(v.Options),
		})
	}
	shipFrom, _ := enumtext.Parse[identityv1.Province](l.ShipFrom)
	return &listingv1.Listing{
		Id:               l.ID,
		Title:            l.Title,
		Description:      l.Description,
		Price:            l.Price,
		Currency:         l.Currency,
		Status:           wireStatus(l.Status),
		SellerId:         l.SellerID,
		ShopId:           l.ShopID,
		ImageKeys:        l.ImageKeys,
		CategoryId:       l.CategoryID,
		Stock:            l.Stock,
		Variants:         variants,
		ShipFromProvince: shipFrom,
		BrandCode:        l.BrandCode,
		BrandOther:       l.BrandOther,
		OriginCountry:    l.OriginCountry,
		WeightGrams:      l.WeightGrams,
	}
}

// toWireList maps a slice of domain listings to wire messages.
func toWireList(items []store.Listing) []*listingv1.Listing {
	wire := make([]*listingv1.Listing, 0, len(items))
	for _, l := range items {
		wire = append(wire, toWire(l))
	}
	return wire
}

func wireStatus(s store.ListingStatus) listingv1.ListingStatus {
	wire, _ := enumtext.Parse[listingv1.ListingStatus](string(s))
	return wire
}

// toWireFor maps a listing for a specific reader: the owner sees reason, note
// and decision time; moderators and internal services also see screen flags;
// everyone else gets no moderation info.
func toWireFor(ctx context.Context, l store.Listing) *listingv1.Listing {
	w := toWire(l)
	id := principalOwner(ctx)
	staff := seesModeration(ctx)
	owner := id != "" && id == l.SellerID
	if owner || staff {
		w.Moderation = moderationWire(l, true, staff)
	}
	return w
}

func flagsWire(flags []store.ScreenFlag) []*listingv1.ScreenFlag {
	out := make([]*listingv1.ScreenFlag, 0, len(flags))
	for _, f := range flags {
		w := &listingv1.ScreenFlag{Keyword: f.Keyword}
		w.Reason, _ = enumtext.Parse[listingv1.ModerationReason](f.Reason)
		switch {
		case f.Keyword != "":
			w.Source = listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_KEYWORD
		case f.Reason != "":
			w.Source = listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_AI
		case f.Unreadable:
			w.Source = listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_AI_UNREADABLE
		}
		out = append(out, w)
	}
	return out
}

// moderationWire builds ModerationInfo; note and flags only when asked. It
// returns nil when the listing has no moderation data.
func moderationWire(l store.Listing, withNote, withFlags bool) *listingv1.ModerationInfo {
	if l.ModerationReasonCode == "" && l.ModerationNote == "" && len(l.ScreenFlags) == 0 && l.ModerationDecidedAt.IsZero() {
		return nil
	}
	reason, _ := enumtext.Parse[listingv1.ModerationReason](l.ModerationReasonCode)
	m := &listingv1.ModerationInfo{Reason: reason}
	if withNote {
		m.Note = l.ModerationNote
	}
	if withFlags {
		m.Flags = flagsWire(l.ScreenFlags)
	}
	if !l.ModerationDecidedAt.IsZero() {
		m.DecidedAt = timestamppb.New(l.ModerationDecidedAt)
	}
	return m
}
