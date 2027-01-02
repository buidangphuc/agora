package order

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

// ErrReorderNotOwner is returned when a caller tries to reorder an order that
// belongs to another user. Reorder is owner-scoped: only the buyer who placed
// the order may re-add its items to their cart.
var ErrReorderNotOwner = errors.New("cannot reorder another user's order")

type CartService struct {
	repo         store.CartRepository
	orderRepo    store.OrderRepository
	domainClient upstream.DomainClient
	logger       *slog.Logger
	flash        FlashSaleClient
}

// FlashSaleClient is the read side of the promotion service's FlashSaleService that the
// cart needs to price a line at the active flash sale price.
type FlashSaleClient interface {
	GetActiveFlashSale(ctx context.Context, in *promotionv1.GetActiveFlashSaleRequest, opts ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error)
}

// CartOption configures optional CartService collaborators.
type CartOption func(*CartService)

// WithFlashSaleClient prices cart adds at the active flash sale price. A nil or
// typed-nil client is treated as "no client".
func WithFlashSaleClient(c FlashSaleClient) CartOption {
	return func(s *CartService) {
		if c == nil {
			return
		}
		if v := reflect.ValueOf(c); v.Kind() == reflect.Pointer && v.IsNil() {
			return
		}
		s.flash = c
	}
}

func NewCartService(repo store.CartRepository, orderRepo store.OrderRepository, domainClient upstream.DomainClient, logger *slog.Logger, opts ...CartOption) (*CartService, error) {
	if logger == nil {
		logger = slog.Default()
	}
	s := &CartService{
		repo:         repo,
		orderRepo:    orderRepo,
		domainClient: domainClient,
		logger:       logger,
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.flash == nil {
		return nil, errors.New("cart service: flash sale client is required")
	}
	return s, nil
}

func (s *CartService) GetCart(ctx context.Context, userID string) ([]store.CartItem, int64, error) {
	items, err := s.repo.GetCart(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	var subtotal int64
	for _, it := range items {
		subtotal += it.UnitPrice*int64(it.Quantity) - it.BundleDiscount
	}
	return items, subtotal, nil
}

var (
	ErrVariantRequired = errors.New("choose a variant of this listing")
	ErrVariantUnknown  = errors.New("the listing has no such variant")
)

type VariantError struct {
	ItemID    string
	ListingID string
	Err       error
}

func (e *VariantError) Error() string { return e.Err.Error() + ": listing " + e.ListingID }

func (e *VariantError) Unwrap() error { return e.Err }

func listingReadError(listingID string, err error) error {
	if status.Code(err) == codes.NotFound {
		return fmt.Errorf("%w: listing %q: %w", ErrListingNotFound, listingID, err)
	}
	return fmt.Errorf("get listing %q from domain: %w", listingID, err)
}

func (s *CartService) AddToCart(ctx context.Context, userID, listingID, variantID string, quantity int32) ([]store.CartItem, int64, error) {
	item, err := s.cartLine(ctx, userID, listingID, variantID, quantity)
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.repo.AddItem(ctx, item); err != nil {
		return nil, 0, err
	}
	return s.GetCart(ctx, userID)
}

func (s *CartService) cartLine(ctx context.Context, userID, listingID, variantID string, quantity int32) (store.CartItem, error) {
	if quantity <= 0 {
		quantity = 1
	}

	// Fetch listing info from domain service
	resp, err := s.domainClient.GetListing(ctx, &listingv1.GetListingRequest{Id: listingID})
	if err != nil {
		return store.CartItem{}, listingReadError(listingID, err)
	}
	listing := resp.GetListing()
	if listing == nil {
		return store.CartItem{}, fmt.Errorf("listing %q not found", listingID)
	}

	unitPrice := listing.GetPrice()
	title := listing.GetTitle()
	variantName := ""
	imageURL := ""
	if len(listing.GetImageKeys()) > 0 {
		imageURL = listing.GetImageKeys()[0]
	}

	variant, err := listingVariant(listing, variantID)
	if err != nil {
		return store.CartItem{}, &VariantError{ListingID: listingID, Err: err}
	}
	if variant != nil {
		variantName = variant.GetName()
		if variant.GetPrice() > 0 {
			unitPrice = variant.GetPrice()
		}
		if variant.GetImageUrl() != "" {
			imageURL = variant.GetImageUrl()
		}
	}

	unitPrice = s.flashPrice(ctx, listingID, variantID, unitPrice)

	sellerID := listing.GetSellerId()

	item := store.CartItem{
		UserID:      userID,
		ListingID:   listingID,
		VariantID:   variantID,
		Quantity:    quantity,
		UnitPrice:   unitPrice,
		Title:       title,
		VariantName: variantName,
		ImageURL:    imageURL,
		SellerID:    sellerID,
		ShopID:      listing.GetShopId(),
	}

	return item, nil
}

func listingVariant(l *listingv1.Listing, variantID string) (*listingv1.Variant, error) {
	if variantID == "" {
		if len(l.GetVariants()) > 0 {
			return nil, ErrVariantRequired
		}
		return nil, nil
	}
	for _, v := range l.GetVariants() {
		if v.GetId() == variantID {
			return v, nil
		}
	}
	return nil, ErrVariantUnknown
}

func (s *CartService) UpdateCartItem(ctx context.Context, userID, itemID string, quantity int32) ([]store.CartItem, int64, error) {
	bundleID, err := s.bundleOfLine(ctx, userID, itemID)
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.repo.UpdateItem(ctx, userID, itemID, quantity); err != nil {
		return nil, 0, err
	}
	if err := s.dropBundleTag(ctx, userID, bundleID); err != nil {
		return nil, 0, err
	}
	return s.GetCart(ctx, userID)
}

func (s *CartService) RemoveFromCart(ctx context.Context, userID, itemID string) ([]store.CartItem, int64, error) {
	bundleID, err := s.bundleOfLine(ctx, userID, itemID)
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.repo.RemoveItem(ctx, userID, itemID); err != nil {
		return nil, 0, err
	}
	if err := s.dropBundleTag(ctx, userID, bundleID); err != nil {
		return nil, 0, err
	}
	return s.GetCart(ctx, userID)
}

func (s *CartService) ClearCart(ctx context.Context, userID string) error {
	return s.repo.ClearCart(ctx, userID)
}

// Reorder ("Mua lại") loads a past order owned by the caller and re-adds each of
// its items to the caller's cart via the existing AddToCart path, then returns
// the updated cart. It is owner-scoped: only the buyer who placed the order may
// reorder it. Re-adding through AddToCart re-prices every line at the current
// listing price (mirrors AddToCart) rather than trusting the historical snapshot.
func (s *CartService) Reorder(ctx context.Context, userID, orderID string) ([]store.CartItem, int64, error) {
	if orderID == "" {
		// Treat an empty id as "no such order" so anonymous/empty input never panics.
		return nil, 0, store.ErrOrderNotFound
	}
	if s.orderRepo == nil {
		return nil, 0, fmt.Errorf("reorder: order repository not configured")
	}

	order, err := s.orderRepo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, 0, err
	}

	// Owner-scoped: a buyer may only reorder their own past order.
	if order.BuyerID != userID {
		return nil, 0, ErrReorderNotOwner
	}

	// Re-add each item through the existing cart add path so pricing, variant
	// resolution and the upsert/merge semantics are identical to AddToCart.
	lines := make([]store.CartItem, 0, len(order.Items))
	for _, it := range order.Items {
		if it.ListingID == "" {
			continue
		}
		line, err := s.cartLine(ctx, userID, it.ListingID, it.VariantID, it.Quantity)
		if err != nil {
			return nil, 0, fmt.Errorf("reorder add item %q: %w", it.ListingID, err)
		}
		lines = append(lines, line)
	}
	for _, line := range lines {
		if _, err := s.repo.AddItem(ctx, line); err != nil {
			return nil, 0, fmt.Errorf("reorder add item %q: %w", line.ListingID, err)
		}
	}

	return s.GetCart(ctx, userID)
}

// flashPrice returns the active flash sale price for the line when it is valid
// (0 < sale_price < regular, campaign variant empty or equal); otherwise regular.
// A promotion error never blocks the add.
func (s *CartService) flashPrice(ctx context.Context, listingID, variantID string, regular int64) int64 {
	if s.flash == nil {
		return regular
	}
	resp, err := s.flash.GetActiveFlashSale(ctx, &promotionv1.GetActiveFlashSaleRequest{ListingId: listingID})
	if err != nil {
		s.logger.WarnContext(ctx, "flash sale lookup failed; using regular price", "listing_id", listingID, "err", err)
		return regular
	}
	c := resp.GetCampaign()
	if !resp.GetActive() || c == nil {
		return regular
	}
	if c.GetVariantId() != "" && c.GetVariantId() != variantID {
		return regular
	}
	if p := c.GetSalePrice(); p > 0 && p < regular {
		return p
	}
	return regular
}
