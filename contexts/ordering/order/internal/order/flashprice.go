package order

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var (
	// ErrPriceChanged: a cart line's price no longer matches the advertised price
	// (flash sale started, ended, or its hold was refused). The lines were
	// re-priced; nothing is held and no order exists. -> FAILED_PRECONDITION.
	ErrPriceChanged = errors.New("price changed")
	// ErrFlashBuyerLimit: the lines of one campaign exceed what the buyer may still
	// buy at the sale price. Nothing is held and the prices stay. -> FAILED_PRECONDITION.
	ErrFlashBuyerLimit = errors.New("flash sale limit per buyer exceeded")
	// ErrPromotionUnavailable: a flash-priced line could not be confirmed or held
	// because the promotion service failed. Nothing is placed. -> UNAVAILABLE.
	ErrPromotionUnavailable = errors.New("promotion service unavailable")
)

// FlashBuyerLimitError is an ErrFlashBuyerLimit. Allowed is what the buyer may
// still buy; it is valid only when Known, a hold refused in a race tells no number.
type FlashBuyerLimitError struct {
	Allowed int64
	Known   bool
}

func (e *FlashBuyerLimitError) Error() string { return ErrFlashBuyerLimit.Error() }

func (e *FlashBuyerLimitError) Unwrap() error { return ErrFlashBuyerLimit }

// OrderFlashClient is the part of the promotion service's FlashSaleService checkout
// needs: the price lookup and the three stock-hold RPCs.
type OrderFlashClient interface {
	GetActiveFlashSale(ctx context.Context, in *promotionv1.GetActiveFlashSaleRequest, opts ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error)
	ReserveFlashSaleStock(ctx context.Context, in *promotionv1.ReserveFlashSaleStockRequest, opts ...grpc.CallOption) (*promotionv1.ReserveFlashSaleStockResponse, error)
	CommitFlashSaleStock(ctx context.Context, in *promotionv1.CommitFlashSaleStockRequest, opts ...grpc.CallOption) (*promotionv1.CommitFlashSaleStockResponse, error)
	ReleaseFlashSaleStock(ctx context.Context, in *promotionv1.ReleaseFlashSaleStockRequest, opts ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error)
}

// WithOrderFlashSaleClient prices and holds flash-sale lines at checkout. A nil or
// typed-nil client means "none": every line is priced at the regular price and no
// hold, commit or release call is made.
func WithOrderFlashSaleClient(c OrderFlashClient) OrderServiceOption {
	return func(s *OrderService) {
		if c == nil {
			return
		}
		if v := reflect.ValueOf(c); v.Kind() == reflect.Pointer && v.IsNil() {
			return
		}
		s.orderFlash = c
	}
}

// FlashReservationID is the promotion service hold id of one order line.
func FlashReservationID(orderID, listingID, variantID string) string {
	return orderID + ":" + listingID + ":" + variantID
}

// flashLine is a cart line charged at an active flash sale price.
type flashLine struct {
	campaignID string
	regular    int64
}

// flashHold is a hold recorded in Phase A (or sent and unconfirmed).
type flashHold struct {
	reservationID string
}

// regularPrice is the line's non-flash price: the variant price when > 0, else the
// listing price.
func regularPrice(l *listingv1.Listing, variantID string) int64 {
	p := l.GetPrice()
	if variantID != "" {
		for _, v := range l.GetVariants() {
			if v.GetId() == variantID && v.GetPrice() > 0 {
				return v.GetPrice()
			}
		}
	}
	return p
}

type flashLookup struct {
	resp *promotionv1.GetActiveFlashSaleResponse
	err  error
}

// advertisedPrice mirrors CartService.flashPrice: the active campaign's sale price
// when valid (0 < sale < regular, campaign variant empty or equal), else regular.
func advertisedPrice(resp *promotionv1.GetActiveFlashSaleResponse, variantID string, regular int64) (price int64, campaignID string) {
	c := resp.GetCampaign()
	if !resp.GetActive() || c == nil {
		return regular, ""
	}
	if c.GetVariantId() != "" && c.GetVariantId() != variantID {
		return regular, ""
	}
	if p := c.GetSalePrice(); p > 0 && p < regular {
		return p, c.GetId()
	}
	return regular, ""
}

// precheckPrices runs before the saga exists. It re-derives each selected line's
// advertised price and compares it with the cart price. Any differing line is
// re-priced in the buyer's cart and ErrPriceChanged is returned (nothing held).
// On success it returns the flash lines keyed by cart item id.
//
// A regular price <= 0 means the listing price is unknown: there is nothing to
// compare against, so the line proceeds at its cart price with no flash handling.
func (s *OrderService) precheckPrices(ctx context.Context, buyerID string, items []store.CartItem) (map[string]flashLine, error) {
	bundleDropped, berr := s.untagInvalidBundles(ctx, buyerID, items)
	if berr != nil {
		return nil, berr
	}
	listings := map[string]*listingv1.Listing{}
	lookups := map[string]flashLookup{}
	for _, it := range items {
		if _, ok := listings[it.ListingID]; ok {
			continue
		}
		resp, err := s.domainClient.GetListing(ctx, &listingv1.GetListingRequest{Id: it.ListingID})
		if err != nil {
			if bundleDropped {
				return nil, ErrPriceChanged
			}
			return nil, listingReadError(it.ListingID, err)
		}
		if resp.GetListing() == nil && s.orderFlash != nil {
			if bundleDropped {
				return nil, ErrPriceChanged
			}
			// Fail closed when flash pricing is wired: with no listing there is no
			// price to verify the cart against. Without a flash client a nil listing
			// is treated as an unknown price (see below), which keeps the legacy
			// fakeDomainClient fixture (empty GetListing response) working.
			return nil, fmt.Errorf("listing %q not found in domain", it.ListingID)
		}
		listings[it.ListingID] = resp.GetListing()
		if s.orderFlash != nil && regularPriceKnown(resp.GetListing(), items, it.ListingID) {
			r, ferr := s.orderFlash.GetActiveFlashSale(ctx, &promotionv1.GetActiveFlashSaleRequest{ListingId: it.ListingID})
			lookups[it.ListingID] = flashLookup{resp: r, err: ferr}
		}
	}

	for _, it := range items {
		listing := listings[it.ListingID]
		if listing == nil {
			continue
		}
		if _, err := listingVariant(listing, it.VariantID); err != nil {
			if bundleDropped {
				return nil, ErrPriceChanged
			}
			return nil, &VariantError{ItemID: it.ID, ListingID: it.ListingID, Err: err}
		}
	}

	for i := range items {
		listing := listings[items[i].ListingID]
		if shopID := listing.GetShopId(); shopID != "" {
			items[i].ShopID = shopID
		}
		items[i].ShipFromProvince = int32(listing.GetShipFromProvince())
	}

	flash := map[string]flashLine{}
	fixes := map[string]int64{} // cart item id -> corrected price
	unavailable := false
	for _, it := range items {
		regular := regularPrice(listings[it.ListingID], it.VariantID)
		if regular <= 0 {
			continue
		}
		want, campaign := regular, ""
		if lk, ok := lookups[it.ListingID]; ok {
			if lk.err != nil {
				s.logger.WarnContext(ctx, "flash sale lookup failed at checkout",
					"listing_id", it.ListingID, "err", lk.err)
				switch {
				case it.UnitPrice > regular:
					fixes[it.ID] = regular
				case it.UnitPrice < regular:
					unavailable = true
				}
				continue
			}
			want, campaign = advertisedPrice(lk.resp, it.VariantID, regular)
		}
		if it.UnitPrice != want {
			fixes[it.ID] = want
			continue
		}
		if campaign != "" {
			flash[it.ID] = flashLine{campaignID: campaign, regular: regular}
		}
	}

	if len(fixes) > 0 || bundleDropped {
		for id, price := range fixes {
			if err := s.cartRepo.UpdateItemPrice(ctx, buyerID, id, price); err != nil {
				s.logger.ErrorContext(ctx, "failed to re-price cart line",
					"item_id", id, "err", err)
			}
		}
		return nil, ErrPriceChanged
	}
	if unavailable {
		return nil, ErrPromotionUnavailable
	}
	if err := checkBuyerLimits(items, flash, lookups); err != nil {
		return nil, err
	}
	return flash, nil
}

func checkBuyerLimits(items []store.CartItem, flash map[string]flashLine, lookups map[string]flashLookup) error {
	units := map[string]int64{}
	for _, it := range items {
		fl, ok := flash[it.ID]
		if !ok {
			continue
		}
		units[fl.campaignID] += int64(it.Quantity)
		if left := lookups[it.ListingID].resp.BuyerRemaining; left != nil && units[fl.campaignID] > *left {
			return &FlashBuyerLimitError{Allowed: *left, Known: true}
		}
	}
	return nil
}

// regularPriceKnown reports whether any selected line of the listing has a known
// regular price (otherwise no flash lookup is needed).
func regularPriceKnown(l *listingv1.Listing, items []store.CartItem, listingID string) bool {
	for _, it := range items {
		if it.ListingID == listingID && regularPrice(l, it.VariantID) > 0 {
			return true
		}
	}
	return false
}

// holdFlashLine reserves the flash stock of one line (Phase A). A refusal re-prices
// the line to its regular price (ErrPriceChanged), except for the limit per buyer
// (ErrFlashBuyerLimit), which leaves the price; a transport error is
// ErrPromotionUnavailable. The hold is recorded whenever it may exist.
func (s *OrderService) holdFlashLine(ctx context.Context, buyerID string, g *sellerGroup, it store.CartItem, fl flashLine) error {
	id := FlashReservationID(g.orderID, it.ListingID, it.VariantID)
	resp, err := s.orderFlash.ReserveFlashSaleStock(ctx, &promotionv1.ReserveFlashSaleStockRequest{
		ReservationId:     id,
		CampaignId:        fl.campaignID,
		ListingId:         it.ListingID,
		VariantId:         it.VariantID,
		Quantity:          int64(it.Quantity),
		ExpectedSalePrice: it.UnitPrice,
		BuyerId:           buyerID,
	})
	if err != nil {
		// The hold may have been applied; release it by id on compensation.
		g.flashHolds = append(g.flashHolds, flashHold{reservationID: id})
		s.logger.WarnContext(ctx, "flash stock hold failed", "listing_id", it.ListingID, "err", err)
		return fmt.Errorf("%w: %w", ErrPromotionUnavailable, err)
	}
	if !resp.GetReserved() {
		s.logger.WarnContext(ctx, "flash stock hold refused",
			"listing_id", it.ListingID, "reason", enumtext.Of(resp.GetRefusal()))
		if resp.GetRefusal() == promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_BUYER_LIMIT {
			return &FlashBuyerLimitError{}
		}
		if uerr := s.cartRepo.UpdateItemPrice(ctx, buyerID, it.ID, fl.regular); uerr != nil {
			s.logger.ErrorContext(ctx, "failed to re-price cart line",
				"item_id", it.ID, "err", uerr)
		}
		return ErrPriceChanged
	}
	g.flashHolds = append(g.flashHolds, flashHold{reservationID: id})
	return nil
}

// commitFlashHolds confirms every hold (Phase B, before the domain commit).
func (s *OrderService) commitFlashHolds(ctx context.Context, groups []*sellerGroup) error {
	for _, g := range groups {
		for _, h := range g.flashHolds {
			resp, err := s.orderFlash.CommitFlashSaleStock(ctx, &promotionv1.CommitFlashSaleStockRequest{ReservationId: h.reservationID})
			if err != nil {
				return fmt.Errorf("%w: commit flash hold %s: %w", ErrPromotionUnavailable, h.reservationID, err)
			}
			if !resp.GetCommitted() {
				return fmt.Errorf("%w: flash hold %s not committed", ErrPromotionUnavailable, h.reservationID)
			}
		}
	}
	return nil
}

func flashHoldIDs(groups []*sellerGroup) []string {
	var ids []string
	for _, g := range groups {
		for _, h := range g.flashHolds {
			ids = append(ids, h.reservationID)
		}
	}
	return ids
}

type flashReleaseOutcome struct {
	settled  bool
	recorded bool
}

// releaseFlashHolds releases every flash hold of a failed attempt on a fresh
// context. An owed hold stays recorded on the saga for the sweep.
func (s *OrderService) releaseFlashHolds(ctx context.Context, sagaID string, groups []*sellerGroup) flashReleaseOutcome {
	ids := flashHoldIDs(groups)
	if len(ids) == 0 {
		return flashReleaseOutcome{settled: true, recorded: true}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.timeout)
	defer cancel()
	err := s.sagaRepo.RecordFlashHolds(ctx, sagaID, ids)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to record flash holds before releasing them",
			"saga_id", sagaID, "err", err)
	}
	return flashReleaseOutcome{settled: s.releaseRecordedFlashHolds(ctx, sagaID, ids, never) == nil, recorded: err == nil}
}

func (s *OrderService) releaseRecordedFlashHolds(ctx context.Context, sagaID string, ids []string, stopOn func(error) bool) error {
	var failed error
	for _, id := range ids {
		if err := s.releaseFlashHold(ctx, id); err != nil {
			s.logger.ErrorContext(ctx, "flash hold release failed; the sweep retries it",
				"reservation_id", id, "saga_id", sagaID, "err", err)
			failed = err
			if stopOn(err) {
				return err
			}
			continue
		}
		if err := s.sagaRepo.ClearFlashHold(ctx, sagaID, id); err != nil {
			s.logger.ErrorContext(ctx, "failed to clear a released flash hold", "saga_id", sagaID, "err", err)
			failed = err
		}
	}
	return failed
}

func (s *OrderService) releaseFlashHold(ctx context.Context, id string) error {
	_, err := s.orderFlash.ReleaseFlashSaleStock(ctx, &promotionv1.ReleaseFlashSaleStockRequest{ReservationId: id})
	return err
}

// releaseOrderFlashHolds releases the flash hold of every item of a cancelled
// order (a failure is logged and never fails the cancel; releasing a hold that
// never existed is a no-op in the promotion service). The claim marked the order as owing
// the release; the mark is cleared only when every release succeeded, otherwise
// SweepOwedReleases repeats it.
func (s *OrderService) releaseOrderFlashHolds(ctx context.Context, order store.Order) {
	_ = s.settleOrderFlashHolds(context.WithoutCancel(ctx), order, never)
}

func (s *OrderService) settleOrderFlashHolds(ctx context.Context, order store.Order, stopOn func(error) bool) error {
	// Its own deadline, like releaseFlashHolds: a stock release that used up the
	// shared inline budget must not starve these calls.
	ctx, cancel := context.WithTimeout(ctx, s.releaseCfg.timeout)
	defer cancel()
	items := order.Items
	if len(items) == 0 {
		full, err := s.orderRepo.GetOrder(ctx, order.ID)
		if err != nil {
			s.logger.ErrorContext(ctx, "cannot load cancelled order items to release flash holds",
				"order_id", order.ID, "err", err)
			return fmt.Errorf("load items of order %s: %w", order.ID, err)
		}
		items = full.Items
	}
	var failed error
	for _, it := range items {
		id := FlashReservationID(order.ID, it.ListingID, it.VariantID)
		if err := s.releaseFlashHold(ctx, id); err != nil {
			s.logger.ErrorContext(ctx, "flash hold release failed for a cancelled order; the sweep retries it",
				"reservation_id", id, "err", err)
			failed = err
			if stopOn(err) {
				return err
			}
		}
	}
	if failed != nil {
		return failed
	}
	if err := s.orderRepo.ClearFlashReleaseOwed(ctx, order.ID); err != nil {
		s.logger.ErrorContext(ctx, "failed to clear the flash release mark", "order_id", order.ID, "err", err)
	}
	return nil
}

func never(error) bool { return false }

func isPromotionDown(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}

func (s *OrderService) SweepOwedReleases(ctx context.Context, now time.Time) error {
	s.owedMu.Lock()
	defer s.owedMu.Unlock()
	cancelledBefore := now.Add(-s.releaseCfg.timeout)
	promotionDown, err := s.sweepOwedFlashReleases(ctx, cancelledBefore)
	if promotionDown || ctx.Err() != nil {
		return err
	}
	return errors.Join(err, s.sweepOwedXu(ctx))
}

func (s *OrderService) sweepOwedFlashReleases(ctx context.Context, cancelledBefore time.Time) (promotionDown bool, err error) {
	page, err := s.orderRepo.ListFlashReleaseOwed(ctx, cancelledBefore, s.owedFlashAfter, lifecycleBatch)
	if err == nil && len(page) == 0 && s.owedFlashAfter != (store.OwedReleaseCursor{}) {
		s.owedFlashAfter = store.OwedReleaseCursor{}
		page, err = s.orderRepo.ListFlashReleaseOwed(ctx, cancelledBefore, s.owedFlashAfter, lifecycleBatch)
	}
	if err != nil {
		return false, fmt.Errorf("find cancelled orders owing a flash release: %w", err)
	}
	for _, o := range page {
		if ctx.Err() != nil {
			return false, nil
		}
		err := s.settleOrderFlashHolds(ctx, o, isPromotionDown)
		s.owedFlashAfter = store.OwedReleaseCursor{UpdatedAt: o.UpdatedAt, ID: o.ID}
		if err != nil && isPromotionDown(err) {
			return true, nil
		}
	}
	if len(page) < lifecycleBatch {
		s.owedFlashAfter = store.OwedReleaseCursor{}
	}
	return false, nil
}
