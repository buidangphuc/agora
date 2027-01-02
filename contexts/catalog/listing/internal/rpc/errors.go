package rpc

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"strconv"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

const (
	msgNotFound      = "not_found"
	msgStatusChange  = "listing status does not allow this change"
	msgStatusDecide  = "listing status does not allow this decision"
	msgNotReservable = "listing is not reservable"
	msgListingCap    = "listing limit of the current plan reached"
	msgEntitlements  = "plan entitlements unavailable"
	reasonListingCap = "PLAN_LISTING_LIMIT"
	msgFeaturedCap   = "featured listings limit of the current plan exceeded"
	reasonFeatured   = "PLAN_FEATURED_LIMIT"
	errorDomain      = "listing"
	msgSellerErased  = "account no longer exists"
	msgShopRequired  = "open a shop before selling"
	reasonNoShop     = "SHOP_REQUIRED"
	msgNotSelling    = "the shop may not sell now"
	reasonNotSelling = "SHOP_NOT_SELLING"
	msgReusedID      = "reservation_id already used for a different listing, variant or quantity"
	msgKeyTaken      = "return_key already used for other units"
	msgAboveSold     = "more units than are left of the reservation"
	msgNotCommitted  = "reservation is not committed"
	msgReleased      = "reservation already released; reserve with a new reservation_id"
)

func newErrorTable() grpcx.ErrorTable {
	t, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: store.ErrNotFound, Code: codes.NotFound, Message: msgNotFound},
		grpcx.Rule{Target: store.ErrVariantNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrReservationNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrCategoryNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: store.ErrBundleNotFound, Code: codes.NotFound, Message: msgNotFound},
		grpcx.Rule{Target: store.ErrShopNotFound, Code: codes.NotFound, Message: msgNotFound},
		grpcx.Rule{Target: listing.ErrShopUnavailable, Code: codes.Unavailable, Message: "shop unavailable"},
		grpcx.Rule{Target: listing.ErrStatusLocked, Code: codes.FailedPrecondition, Message: msgStatusChange, Reason: "LISTING_LOCKED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrStatusChanged, Code: codes.FailedPrecondition, Message: msgStatusChange, Reason: "LISTING_CHANGED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrReservationReleased, Code: codes.FailedPrecondition, Message: msgReleased, Reason: "RESERVATION_RELEASED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrListingNotReservable, Code: codes.FailedPrecondition, Message: msgNotReservable, Reason: "LISTING_NOT_RESERVABLE", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrStockBelowZero, Code: codes.FailedPrecondition, Reason: "STOCK_BELOW_ZERO", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrVariantReserved, Code: codes.FailedPrecondition, Reason: "VARIANT_RESERVED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrCategoryUnknown, Code: codes.InvalidArgument, Reason: "CATEGORY_UNKNOWN", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrBrandUnknown, Code: codes.InvalidArgument, Reason: "BRAND_UNKNOWN", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrBrandOtherTooLong, Code: codes.InvalidArgument, Reason: "BRAND_OTHER_TOO_LONG", Domain: errorDomain, Metadata: map[string]string{"max": strconv.Itoa(listing.MaxBrandOtherRunes)}},
		grpcx.Rule{Target: listing.ErrOriginInvalid, Code: codes.InvalidArgument, Reason: "ORIGIN_COUNTRY_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrWeightInvalid, Code: codes.InvalidArgument, Reason: "WEIGHT_OUT_OF_RANGE", Domain: errorDomain, Metadata: map[string]string{"min": "1", "max": strconv.Itoa(listing.MaxWeightGrams)}},
		grpcx.Rule{Target: store.ErrSKUTaken, Code: codes.AlreadyExists, Reason: "SKU_TAKEN", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrStockOverflow, Code: codes.InvalidArgument},
		grpcx.Rule{Target: store.ErrVariantInvalid, Code: codes.InvalidArgument},
		grpcx.Rule{Target: listing.ErrTitleInvalid, Code: codes.InvalidArgument, Reason: "TITLE_LENGTH", Domain: errorDomain, Metadata: map[string]string{"min": "1", "max": strconv.Itoa(listing.MaxTitleRunes)}},
		grpcx.Rule{Target: listing.ErrDescriptionTooLong, Code: codes.InvalidArgument, Reason: "DESCRIPTION_TOO_LONG", Domain: errorDomain, Metadata: map[string]string{"max": strconv.Itoa(listing.MaxDescriptionRunes)}},
		grpcx.Rule{Target: listing.ErrCurrencyUnsupported, Code: codes.InvalidArgument, Reason: "CURRENCY_NOT_SUPPORTED", Domain: errorDomain, Metadata: map[string]string{"currency": listing.Currency}},
		grpcx.Rule{Target: listing.ErrSKUInvalid, Code: codes.InvalidArgument, Reason: "SKU_INVALID", Domain: errorDomain, Metadata: map[string]string{"max": strconv.Itoa(listing.MaxSKULength)}},
		grpcx.Rule{Target: listing.ErrVariantImageInvalid, Code: codes.InvalidArgument, Reason: "VARIANT_IMAGE_INVALID", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrVariantTextInvalid, Code: codes.InvalidArgument, Reason: "VARIANT_TEXT_INVALID", Domain: errorDomain, Metadata: map[string]string{"max": strconv.Itoa(variantoptions.List().CustomTextMaxLength)}},
		grpcx.Rule{Target: listing.ErrPriceInvalid, Code: codes.InvalidArgument, Reason: "PRICE_OUT_OF_RANGE", Domain: errorDomain, Metadata: map[string]string{"min": "1", "max": strconv.Itoa(listing.MaxPrice)}},
		grpcx.Rule{Target: listing.ErrStockInvalid, Code: codes.InvalidArgument},
		grpcx.Rule{Target: listing.ErrVariantPriceInvalid, Code: codes.InvalidArgument, Reason: "VARIANT_PRICE_OUT_OF_RANGE", Domain: errorDomain, Metadata: map[string]string{"min": "0", "max": strconv.Itoa(listing.MaxPrice)}},
		grpcx.Rule{Target: listing.ErrVariantOptionInvalid, Code: codes.InvalidArgument},
		grpcx.Rule{Target: listing.ErrOfferBatchInvalid, Code: codes.InvalidArgument},
		grpcx.Rule{Target: objects.ErrContentTypeNotAllowed, Code: codes.InvalidArgument},
		grpcx.Rule{Target: objects.ErrImageSizeInvalid, Code: codes.InvalidArgument, Reason: "IMAGE_SIZE_OUT_OF_RANGE", Domain: errorDomain, Metadata: map[string]string{"max": strconv.Itoa(objects.MaxImageBytes)}},
		grpcx.Rule{Target: store.ErrReservationMismatch, Code: codes.FailedPrecondition, Message: msgReusedID, Reason: "RESERVATION_REUSED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrReturnKeyTaken, Code: codes.FailedPrecondition, Message: msgKeyTaken, Reason: "RETURN_KEY_TAKEN", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrReturnAboveReservation, Code: codes.FailedPrecondition, Message: msgAboveSold, Reason: "RETURN_ABOVE_RESERVATION", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrReservationNotCommitted, Code: codes.FailedPrecondition, Message: msgNotCommitted, Reason: "RESERVATION_NOT_COMMITTED", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrTransitionNotAllowed, Code: codes.FailedPrecondition, Message: msgStatusDecide, Reason: "MODERATION_NOT_ALLOWED", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrSellerErased, Code: codes.PermissionDenied, Message: msgSellerErased},
		grpcx.Rule{Target: listing.ErrForbidden, Code: codes.PermissionDenied},
		grpcx.Rule{Target: listing.ErrBundleListingNotOwned, Code: codes.PermissionDenied, Message: "listing not found or not yours"},
		grpcx.Rule{Target: listing.ErrBundleListingCount, Code: codes.InvalidArgument, Message: "a bundle needs 2 to 10 listings", Reason: "BUNDLE_LISTING_COUNT", Domain: errorDomain, Metadata: map[string]string{"min": strconv.Itoa(listing.MinBundleListings), "max": strconv.Itoa(listing.MaxBundleListings)}},
		grpcx.Rule{Target: listing.ErrBundleDuplicateListing, Code: codes.InvalidArgument, Message: "a bundle cannot repeat a listing", Reason: "BUNDLE_LISTING_REPEATED", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrBundleVariantListing, Code: codes.InvalidArgument, Message: "a listing with variants cannot be bundled", Reason: "BUNDLE_LISTING_HAS_VARIANTS", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrBundlePrice, Code: codes.InvalidArgument, Message: "bundle price must be above 0 and below the sum of the listings", Reason: "BUNDLE_PRICE_OUT_OF_RANGE", Domain: errorDomain},
		grpcx.Rule{Target: store.ErrInvalidCursor, Code: codes.InvalidArgument, Message: "invalid cursor"},
		grpcx.Rule{Target: listing.ErrFeaturedInvalid, Code: codes.InvalidArgument, Message: "invalid featured listings"},
		grpcx.Rule{Target: listing.ErrTooManyFeatured, Code: codes.InvalidArgument, Message: "too many featured listings (max 6)", Reason: "FEATURED_TOO_MANY", Domain: errorDomain, Metadata: map[string]string{"max": "6"}},
		grpcx.Rule{Target: listing.ErrTitleRequired, Code: codes.InvalidArgument, Reason: "BUNDLE_TITLE_LENGTH", Domain: errorDomain, Metadata: map[string]string{"min": "1", "max": strconv.Itoa(listing.MaxBundleTitleRunes)}},
		grpcx.Rule{Target: listing.ErrBundleTitleRefused, Code: codes.InvalidArgument, Reason: "BUNDLE_TITLE_REFUSED", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrBundleScreenDown, Code: codes.Unavailable, Reason: "BUNDLE_SCREEN_UNAVAILABLE", Domain: errorDomain},
		grpcx.Rule{Target: listing.ErrTooManyListingIDs, Code: codes.InvalidArgument, Message: "too many ids (max 100)"},
	)
	if err != nil {
		panic(err)
	}
	return t
}

var errorTable = newErrorTable()

func fail(ctx context.Context, err error) error {
	return withDetail(refusalStatus(ctx, err), err)
}

func withDetail(out, err error) error {
	meta := map[string]string{}
	var detail *listing.DetailError
	if errors.As(err, &detail) {
		maps.Copy(meta, detail.Meta)
	}
	var taken *store.SKUTakenError
	if errors.As(err, &taken) {
		meta["sku"] = taken.SKU
	}
	st := status.Convert(out)
	if len(meta) == 0 {
		return out
	}
	for _, d := range st.Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.Metadata == nil {
			info.Metadata = map[string]string{}
		}
		maps.Copy(info.Metadata, meta)
		full, derr := status.New(st.Code(), st.Message()).WithDetails(info)
		if derr != nil {
			return out
		}
		return full.Err()
	}
	return out
}

func refusalStatus(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrListingCapReached) {
		slog.InfoContext(ctx, "listing create rejected at plan cap")
		st := status.New(codes.ResourceExhausted, msgListingCap)
		if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: reasonListingCap, Domain: errorDomain}); derr == nil {
			st = withInfo
		}
		return st.Err()
	}
	if errors.Is(err, store.ErrShopRequired) {
		st := status.New(codes.FailedPrecondition, msgShopRequired)
		if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: reasonNoShop, Domain: errorDomain}); derr == nil {
			st = withInfo
		}
		return st.Err()
	}
	if errors.Is(err, store.ErrShopNotSelling) {
		st := status.New(codes.FailedPrecondition, msgNotSelling)
		if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: reasonNotSelling, Domain: errorDomain}); derr == nil {
			st = withInfo
		}
		return st.Err()
	}
	if errors.Is(err, listing.ErrFeaturedLimit) {
		st := status.New(codes.ResourceExhausted, msgFeaturedCap)
		if withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: reasonFeatured, Domain: errorDomain}); derr == nil {
			st = withInfo
		}
		return st.Err()
	}
	if errors.Is(err, listing.ErrEntitlementsUnavailable) {
		slog.WarnContext(ctx, "plan entitlements unavailable", "err", err)
		return status.Error(codes.Unavailable, msgEntitlements)
	}
	return grpcx.Status(ctx, nil, err, errorTable)
}
