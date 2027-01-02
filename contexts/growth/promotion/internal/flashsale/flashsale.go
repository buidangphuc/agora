package flashsale

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/listing"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
)

const FlagFlashSaleEnabled = "flash-sale-enabled"

const defaultPageSize = 50

type Service struct {
	campaigns store.FlashSaleRepository
	holds     store.FlashHoldRepository
	flags     flags.Evaluator
	listings  listing.Getter
	audit     *auditx.Gate
	logger    *slog.Logger
	nowFn     func() time.Time
}

func New(
	campaigns store.FlashSaleRepository,
	holds store.FlashHoldRepository,
	flags flags.Evaluator,
	listings listing.Getter,
	audit *auditx.Gate,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		campaigns: campaigns,
		holds:     holds,
		flags:     flags,
		listings:  listings,
		audit:     audit,
		logger:    logger,
		nowFn:     time.Now,
	}
}

// ErrInvalidCampaign is returned for malformed CreateCampaign input.
var ErrInvalidCampaign = errors.New("invalid flash sale campaign")

func invalidField(field, why string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalidCampaign, field, why)
}

var (
	ErrListingRequired   = invalidField("listing_id", "is required")
	ErrSalePrice         = invalidField("sale_price", "must be positive")
	ErrStockCap          = invalidField("stock_cap", "must be positive")
	ErrPerBuyerLimit     = invalidField("per_buyer_limit", "must not be negative")
	ErrPeriod            = invalidField("ends_at", "must be after starts_at")
	ErrEndsInPast        = invalidField("ends_at", "must be in the future")
	ErrListingUnknown    = invalidField("listing_id", "not found")
	ErrPriceNotBelow     = invalidField("sale_price", "must be below the listing price")
	ErrVariantNotListing = invalidField("variant_id", "is not a variant of the listing")
)

func priceNotBelow(listingPrice int64) error {
	return refusal.With(ErrPriceNotBelow, map[string]string{"listing_price": refusal.Number(listingPrice)})
}

func hasVariant(l *listingv1.Listing, id string) bool {
	return slices.ContainsFunc(l.GetVariants(), func(v *listingv1.Variant) bool { return v.GetId() == id })
}

// CreateCampaignParams is the validated input for CreateCampaign.
type CreateCampaignParams struct {
	ListingID     string
	VariantID     string
	SalePrice     int64
	StockCap      int64
	PerBuyerLimit int64
	StartsAt      time.Time
	EndsAt        time.Time

	// CallerID is the authenticated principal id; IsAdmin skips the ownership check.
	CallerID string
	IsAdmin  bool

	IdempotencyKey string
}

type idempotentCreator interface {
	LookupIdempotent(ctx context.Context, actorID, key string, now time.Time) (store.IdempotentCampaign, error)
	CreateIdempotent(ctx context.Context, actorID, key, payloadHash string, c store.FlashSaleCampaign, now time.Time) (store.FlashSaleCampaign, bool, error)
}

func payloadHash(c store.FlashSaleCampaign) string {
	raw := strings.Join([]string{
		c.ListingID, c.VariantID,
		strconv.FormatInt(c.SalePrice, 10), strconv.FormatInt(c.StockCap, 10),
		strconv.FormatInt(c.StartsAt.UnixNano(), 10), strconv.FormatInt(c.EndsAt.UnixNano(), 10),
		strconv.FormatInt(c.PerBuyerLimit, 10),
	}, "\x1f")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) validateFields(c store.FlashSaleCampaign) error {
	if c.SalePrice <= 0 {
		return ErrSalePrice
	}
	if c.StockCap <= 0 {
		return ErrStockCap
	}
	if c.PerBuyerLimit < 0 {
		return ErrPerBuyerLimit
	}
	if !c.EndsAt.After(c.StartsAt) {
		return ErrPeriod
	}
	if !c.EndsAt.After(s.nowFn()) {
		return ErrEndsInPast
	}
	return nil
}

func (s *Service) CreateCampaign(ctx context.Context, p CreateCampaignParams) (store.FlashSaleCampaign, error) {
	listingID := strings.TrimSpace(p.ListingID)
	if listingID == "" {
		return store.FlashSaleCampaign{}, ErrListingRequired
	}
	c := store.FlashSaleCampaign{
		ListingID:     listingID,
		VariantID:     strings.TrimSpace(p.VariantID),
		SalePrice:     p.SalePrice,
		StockCap:      p.StockCap,
		PerBuyerLimit: p.PerBuyerLimit,
		StartsAt:      p.StartsAt,
		EndsAt:        p.EndsAt,
	}
	idem, useKey := s.campaigns.(idempotentCreator)
	useKey = useKey && p.IsAdmin && p.IdempotencyKey != ""
	hash := payloadHash(c)
	now := s.nowFn()
	if useKey {
		hit, err := idem.LookupIdempotent(ctx, p.CallerID, p.IdempotencyKey, now)
		switch {
		case err == nil:
			if hit.PayloadHash != hash {
				return store.FlashSaleCampaign{}, store.ErrIdempotencyMismatch
			}
			return hit.Campaign, nil
		case !errors.Is(err, store.ErrIdempotencyNotFound):
			return store.FlashSaleCampaign{}, err
		}
	}
	if err := s.validateFields(c); err != nil {
		return store.FlashSaleCampaign{}, err
	}
	if p.IsAdmin && !useKey && c.VariantID == "" {
		if l, err := listing.Get(ctx, s.listings, s.logger, listingID); err == nil {
			c.SellerID = l.GetSellerId()
		}
	}
	if !p.IsAdmin || useKey || c.VariantID != "" {
		l, err := listing.Get(ctx, s.listings, s.logger, listingID)
		if err != nil {
			if errors.Is(err, listing.ErrNotFound) {
				return store.FlashSaleCampaign{}, ErrListingUnknown
			}
			return store.FlashSaleCampaign{}, err
		}
		if !p.IsAdmin {
			if err := listing.CheckOwner(l, p.CallerID); err != nil {
				return store.FlashSaleCampaign{}, err
			}
		}
		if p.IsAdmin {
			c.SellerID = l.GetSellerId()
		}
		if c.VariantID != "" && !hasVariant(l, c.VariantID) {
			return store.FlashSaleCampaign{}, ErrVariantNotListing
		}
		if c.SalePrice >= l.GetPrice() {
			return store.FlashSaleCampaign{}, priceNotBelow(l.GetPrice())
		}
	}
	if !p.IsAdmin {
		c.SellerID = p.CallerID
	}
	var created store.FlashSaleCampaign
	if !p.IsAdmin {
		var err error
		created, err = s.campaigns.Create(ctx, c)
		if err != nil {
			return store.FlashSaleCampaign{}, err
		}
		return created, nil
	}
	c.ID = store.NewID()
	ev := auditx.Event{
		ActorID:    p.CallerID,
		Action:     auditx.ActionFlashSaleAdminCreate,
		TargetType: auditx.TargetFlashSale,
		TargetID:   c.ID,
		Metadata:   map[string]string{"listing_id": listingID},
	}
	insert := func(ctx context.Context) error {
		var err error
		if useKey {
			created, _, err = idem.CreateIdempotent(ctx, p.CallerID, p.IdempotencyKey, hash, c, now)
		} else {
			created, err = s.campaigns.Create(ctx, c)
		}
		return err
	}
	if err := s.audit.Do(ctx, ev, insert); err != nil {
		return store.FlashSaleCampaign{}, err
	}
	return created, nil
}

type ActiveSale struct {
	Campaign store.FlashSaleCampaign
	// BuyerRemaining is nil for a visitor and for a campaign without a limit.
	BuyerRemaining *int64
}

// GetActiveFlashSale returns the active campaign for a listing, honoring the sale
// window. A buyer who used up the limit of the campaign gets no sale. The flash-sale kill-switch (FlagFlashSaleEnabled, fail-open) suppresses
// the sale when a human turns it OFF during an incident.
func (s *Service) GetActiveFlashSale(ctx context.Context, listingID, buyerID string) (ActiveSale, bool, error) {
	if !s.flashSaleEnabled(ctx) {
		return ActiveSale{}, false, nil
	}
	now := s.nowFn()
	c, err := s.campaigns.GetActiveByListing(ctx, listingID, now)
	if err != nil {
		if errors.Is(err, store.ErrCampaignNotFound) {
			return ActiveSale{}, false, nil
		}
		return ActiveSale{}, false, err
	}
	sale := ActiveSale{Campaign: c}
	if c.PerBuyerLimit == 0 || buyerID == "" || s.holds == nil {
		return sale, true, nil
	}
	units, err := s.holds.BuyerUnits(ctx, c.ID, buyerID, now)
	if err != nil {
		return ActiveSale{}, false, err
	}
	left := c.PerBuyerLimit - units
	if left <= 0 {
		return ActiveSale{}, false, nil
	}
	sale.BuyerRemaining = &left
	return sale, true, nil
}

// ListActiveCampaigns returns a page of currently-active campaigns. The cursor is
// a stringified offset; nextCursor is empty on the last page.
func (s *Service) ListActiveCampaigns(ctx context.Context, cursor string, pageSize int32) ([]store.FlashSaleCampaign, string, error) {
	if !s.flashSaleEnabled(ctx) {
		return nil, "", nil
	}
	limit := int(pageSize)
	if limit <= 0 || limit > 200 {
		limit = defaultPageSize
	}
	offset := 0
	if cursor != "" {
		if n, err := strconv.Atoi(cursor); err == nil && n >= 0 {
			offset = n
		}
	}
	items, err := s.campaigns.ListActive(ctx, s.nowFn(), limit+1, offset)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = strconv.Itoa(offset + limit)
	}
	return items, next, nil
}

// GetFlashSaleStock returns remaining = stock_cap - stock_sold - active holds (floored
// at 0) plus the cap, for the live banner/meter.
func (s *Service) GetFlashSaleStock(ctx context.Context, campaignID string) (remaining, stockCap int64, err error) {
	c, err := s.campaigns.GetByID(ctx, campaignID)
	if err != nil {
		return 0, 0, err
	}
	var held int64
	if s.holds != nil {
		if held, err = s.holds.ActiveHeld(ctx, campaignID, s.nowFn()); err != nil {
			return 0, 0, err
		}
	}
	remaining = c.StockCap - c.StockSold - held
	if remaining < 0 {
		remaining = 0
	}
	return remaining, c.StockCap, nil
}

// Closed set of Reserve refusal reasons.
var (
	reasonNotActive         = enumtext.Of(promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_NOT_ACTIVE)
	reasonPriceChanged      = enumtext.Of(promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_PRICE_CHANGED)
	reasonBuyerLimit        = enumtext.Of(promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_BUYER_LIMIT)
	reasonInsufficientStock = enumtext.Of(promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_INSUFFICIENT_STOCK)
)

var errHoldsNotConfigured = errors.New("flash sale holds are not configured")

var errCancelNotConfigured = errors.New("flash sale cancel is not supported by the repository")

// replayOutcome maps a stored hold to the Reserve outcome: a live or committed hold
// is reserved, a released or expired one is not active.
func (s *Service) replayOutcome(h store.FlashHold) (bool, string) {
	switch h.Status {
	case store.FlashHoldCommitted:
		return true, ""
	case store.FlashHoldReserved:
		if s.nowFn().Before(h.ExpiresAt) {
			return true, ""
		}
	}
	return false, reasonNotActive
}

type ReserveParams struct {
	ReservationID     string
	CampaignID        string
	ListingID         string
	VariantID         string
	BuyerID           string
	Quantity          int64
	ExpectedSalePrice int64
}

// ReserveFlashSaleStock holds p.Quantity units of a campaign under p.ReservationID.
// Idempotent on the reservation id: a replay returns the stored outcome whatever the other
// fields say. The first failing check decides the reason: not_active, price_changed,
// buyer_limit, insufficient_stock.
func (s *Service) ReserveFlashSaleStock(ctx context.Context, p ReserveParams) (bool, string, error) {
	if s.holds == nil {
		return false, "", errHoldsNotConfigured
	}
	stored, err := s.holds.Get(ctx, p.ReservationID)
	if err == nil {
		reserved, reason := s.replayOutcome(stored)
		return reserved, reason, nil
	}
	if !errors.Is(err, store.ErrFlashHoldNotFound) {
		return false, "", err
	}
	if !s.flashSaleEnabled(ctx) {
		return false, reasonNotActive, nil
	}
	c, err := s.campaigns.GetByID(ctx, p.CampaignID)
	if err != nil {
		if errors.Is(err, store.ErrCampaignNotFound) {
			return false, reasonNotActive, nil
		}
		return false, "", err
	}
	now := s.nowFn()
	if (!c.StartsAt.IsZero() && now.Before(c.StartsAt)) || (!c.EndsAt.IsZero() && !now.Before(c.EndsAt)) ||
		c.ListingID != p.ListingID || (c.VariantID != "" && c.VariantID != p.VariantID) {
		return false, reasonNotActive, nil
	}
	if c.SalePrice != p.ExpectedSalePrice {
		return false, reasonPriceChanged, nil
	}
	stored, created, err := s.holds.Reserve(ctx, store.FlashHold{
		ReservationID: p.ReservationID, CampaignID: p.CampaignID, ListingID: p.ListingID, VariantID: p.VariantID,
		BuyerID: p.BuyerID, Quantity: p.Quantity,
	}, now)
	switch {
	case errors.Is(err, store.ErrFlashBuyerLimit):
		return false, reasonBuyerLimit, nil
	case errors.Is(err, store.ErrFlashStockInsufficient):
		return false, reasonInsufficientStock, nil
	case errors.Is(err, store.ErrCampaignNotFound), errors.Is(err, store.ErrCampaignCancelled):
		return false, reasonNotActive, nil
	case err != nil:
		return false, "", err
	case !created:
		reserved, reason := s.replayOutcome(stored)
		return reserved, reason, nil
	}
	return true, "", nil
}

// CommitFlashSaleStock turns a live hold into sold units. Idempotent; false for an
// unknown, released or expired hold. The sale window is not checked.
func (s *Service) CommitFlashSaleStock(ctx context.Context, reservationID string) (bool, error) {
	if s.holds == nil {
		return false, errHoldsNotConfigured
	}
	return s.holds.Commit(ctx, reservationID, s.nowFn())
}

// ReleaseFlashSaleStock returns a hold's units (also after commit). Idempotent;
// false for an unknown reservation.
func (s *Service) ReleaseFlashSaleStock(ctx context.Context, reservationID string) (bool, error) {
	if s.holds == nil {
		return false, errHoldsNotConfigured
	}
	return s.holds.Release(ctx, reservationID, s.nowFn())
}

// flashSaleEnabled evaluates the kill-switch, failing open (true) on any provider
// error so a Flipt outage never disables promotions.
func (s *Service) flashSaleEnabled(ctx context.Context) bool {
	if s.flags == nil {
		return true
	}
	return s.flags.BooleanEnabled(ctx, FlagFlashSaleEnabled, true)
}
