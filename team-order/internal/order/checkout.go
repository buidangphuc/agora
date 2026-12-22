package order

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	orderv1 "github.com/buidangphuc/team-order/generated/platform/order/v1"
	paymentv1 "github.com/buidangphuc/team-order/generated/platform/payment/v1"
	"github.com/buidangphuc/team-order/internal/store"
)

func isMajorCity(city string) bool {
	cityUpper := strings.ToUpper(city)
	return strings.Contains(cityUpper, "HỒ CHÍ MINH") || strings.Contains(cityUpper, "HCM") || strings.Contains(cityUpper, "HÀ NỘI") || strings.Contains(cityUpper, "HN")
}

func (s *OrderService) CalculateShippingFee(city string, itemsSubtotal int64) (int64, bool, string, int32, time.Time) {
	days := int32(4)
	if isMajorCity(city) {
		days = 2
	}
	eta := s.now().Add(time.Duration(days) * 24 * time.Hour)
	if itemsSubtotal >= 500000 {
		return 0, true, "Miễn phí vận chuyển cho đơn hàng từ 500.000 VND", days, eta
	}
	if isMajorCity(city) {
		return 20000, false, "Phí vận chuyển nội thành (20.000 VND)", days, eta
	}
	return 35000, false, "Phí vận chuyển toàn quốc (35.000 VND)", days, eta
}

func (s *OrderService) CreateOrdersFromCart(
	ctx context.Context,
	buyerID string,
	shippingAddr store.Address,
	targetItemIDs []string,
	paymentMethod int32,
	voucherCode string,
	checkoutOpts ...CheckoutOption,
) ([]store.Order, error) {
	var cfg checkoutConfig
	for _, opt := range checkoutOpts {
		opt(&cfg)
	}

	// With a client key the saga header is the dedupe record (design D8), taken
	// BEFORE the cart is read: a replay must work after the first attempt emptied
	// the cart, and concurrent same-key requests collapse here, before reserving.
	var saga store.Saga
	keyed := cfg.idempotencyKey != ""
	if keyed {
		sg, created, err := s.sagaRepo.CreateSaga(ctx, store.Saga{BuyerID: buyerID, IdempotencyKey: cfg.idempotencyKey})
		if err != nil {
			return nil, fmt.Errorf("create saga: %w", err)
		}
		if !created {
			return s.replayCheckout(ctx, buyerID, sg)
		}
		saga = sg
	}
	// abandon frees the key of a keyed saga whose checkout never reserved anything.
	abandon := func(cause error) ([]store.Order, error) {
		if keyed {
			bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.timeout)
			defer cancel()
			if err := s.sagaRepo.UpdateSagaStatus(bg, saga.ID, store.SagaStatusFailed); err != nil {
				s.logger.ErrorContext(ctx, "failed to free the idempotency key of an abandoned checkout",
					"saga_id", saga.ID, "err", err)
			}
		}
		return nil, cause
	}

	cartItems, err := s.cartRepo.GetCart(ctx, buyerID)
	if err != nil {
		return abandon(fmt.Errorf("get cart: %w", err))
	}
	itemsToCheckout := selectItems(cartItems, targetItemIDs)
	if len(itemsToCheckout) == 0 {
		return abandon(ErrEmptyCart)
	}

	// A buyer may not buy their own listing: reject the whole checkout before any
	// stock or voucher is reserved.
	for _, it := range itemsToCheckout {
		if it.SellerID != "" && it.SellerID == buyerID {
			return abandon(ErrSelfPurchase)
		}
	}

	// Price pre-check (before any saga/stock/voucher): see precheckPrices.
	flash, perr := s.precheckPrices(ctx, buyerID, itemsToCheckout)
	if perr != nil {
		return abandon(perr)
	}

	if !keyed {
		// One durable saga header per checkout attempt (AD3).
		sg, _, err := s.sagaRepo.CreateSaga(ctx, store.Saga{BuyerID: buyerID})
		if err != nil {
			return nil, fmt.Errorf("create saga: %w", err)
		}
		saga = sg
	}
	return s.runCheckout(ctx, saga, buyerID, shippingAddr, itemsToCheckout, paymentMethod, voucherCode, cfg.vouchers, flash)
}

// WithVouchers supplies the per-shop and platform voucher codes of a checkout.
func WithVouchers(shop []*orderv1.ShopVoucher, platformCode string) CheckoutOption {
	return func(c *checkoutConfig) {
		slots := &voucherSlots{platformCode: platformCode}
		for _, sv := range shop {
			slots.shops = append(slots.shops, shopVoucherSlot{sellerID: sv.GetSellerId(), code: sv.GetCode()})
		}
		c.vouchers = slots
	}
}

// selectItems returns the cart items to check out: all of them, or only those
// whose id is in targetItemIDs.
func selectItems(cartItems []store.CartItem, targetItemIDs []string) []store.CartItem {
	if len(targetItemIDs) == 0 {
		return cartItems
	}
	idMap := make(map[string]struct{}, len(targetItemIDs))
	for _, id := range targetItemIDs {
		idMap[id] = struct{}{}
	}
	var out []store.CartItem
	for _, it := range cartItems {
		if _, ok := idMap[it.ID]; ok {
			out = append(out, it)
		}
	}
	return out
}

// sellerGroup is one seller's share of a checkout: its cart items, the order id
// they are placed under (pre-generated) and what reserving them produced.
type sellerGroup struct {
	sellerID string
	orderID  string
	items    []store.CartItem

	reservations   []store.Reservation
	flashHolds     []flashHold
	orderItems     []store.OrderItem
	itemsSubtotal  int64
	discountAmount int64
	voucherCode    string
}

// groupBySeller splits items by seller (multi-vendor), sorted by seller id so a
// checkout is deterministic, with one pre-generated order id per group.
func groupBySeller(items []store.CartItem) []*sellerGroup {
	bySeller := map[string]*sellerGroup{}
	var ids []string
	for _, it := range items {
		sellerID := it.SellerID
		if sellerID == "" {
			sellerID = "unknown_seller"
		}
		g, ok := bySeller[sellerID]
		if !ok {
			g = &sellerGroup{sellerID: sellerID, orderID: uuid.NewString()}
			bySeller[sellerID] = g
			ids = append(ids, sellerID)
		}
		g.items = append(g.items, it)
	}
	sort.Strings(ids)
	out := make([]*sellerGroup, 0, len(ids))
	for _, id := range ids {
		out = append(out, bySeller[id])
	}
	return out
}

// runCheckout turns the selected cart items into orders, all of them or none
// (design D6):
//
//	A. reserve every item of every seller group (sorted), plus the voucher hold on
//	   the first group;
//	B. commit every reservation in team-domain, so its TTL sweep can no longer
//	   restore the stock of an order about to exist;
//	C. place every order and bind its reservations in one order_db transaction
//	   (OrderPlacer), which also completes the saga.
//
// Any failure in A or B, or a definite failure in C, compensates every hold of the
// attempt. An ambiguous C error is reconciled by looking the pre-generated order
// ids up before anything is released.
func (s *OrderService) runCheckout(
	ctx context.Context,
	saga store.Saga,
	buyerID string,
	shippingAddr store.Address,
	items []store.CartItem,
	paymentMethod int32,
	voucherCode string,
	slots *voucherSlots,
	flash map[string]flashLine,
) ([]store.Order, error) {
	groups := groupBySeller(items)
	expiresAt := time.Now().Add(s.reservationTTL)
	if paymentMethod <= 0 {
		paymentMethod = 1 // default COD
	}

	// voucherReservationID is the voucher hold placed for this checkout (empty until
	// one is placed). It equals the order id it discounts, so compensation, cancel
	// and the settle-time commit address the same hold with only the order id.
	var voucherReservationIDs []string
	fail := func(cause error) ([]store.Order, error) {
		s.releaseFlashHolds(ctx, groups)
		s.failAndCompensate(ctx, saga.ID, voucherReservationIDs...)
		return nil, cause
	}

	// Phase A — reserve every group.
	for idx, g := range groups {
		if err := s.reserveGroup(ctx, g, buyerID, saga.ID, expiresAt); err != nil {
			return fail(err)
		}
		// Voucher redemption (W1-T2): once per checkout, on the first seller group.
		// A declined voucher aborts the checkout (ErrVoucherRejected).
		if idx == 0 && voucherCode != "" && s.promo != nil {
			discount, verr := s.reserveVoucher(ctx, g.orderID, voucherCode, buyerID, g.itemsSubtotal, g.sellerID)
			if verr != nil {
				return fail(verr)
			}
			g.discountAmount = discount
			g.voucherCode = voucherCode
			voucherReservationIDs = append(voucherReservationIDs, g.orderID)
		}
		// Flash holds follow the stock reservation (and the voucher, which is priced
		// on the flash subtotal); a refusal compensates all of it.
		if s.orderFlash != nil {
			for _, it := range g.items {
				if fl, ok := flash[it.ID]; ok {
					if err := s.holdFlashLine(ctx, buyerID, g, it, fl); err != nil {
						return fail(err)
					}
				}
			}
		}
	}

	var resolved resolvedVouchers
	if slots != nil {
		inputs := make([]quoteGroupInput, 0, len(groups))
		for _, g := range groups {
			inputs = append(inputs, quoteGroupInput{sellerID: g.sellerID, itemsSubtotal: g.itemsSubtotal})
		}
		var verr error
		resolved, verr = s.resolveVouchers(ctx, voucherResolveInput{
			buyerID:               buyerID,
			groups:                inputs,
			slots:                 *slots,
			platformReservationID: "platform:" + saga.ID,
			shopReservationID: func(sellerID string) string {
				for _, g := range groups {
					if g.sellerID == sellerID {
						return g.orderID
					}
				}
				return ""
			},
		})
		voucherReservationIDs = append(voucherReservationIDs, resolved.holds...)
		if verr != nil {
			return fail(verr)
		}
		for _, g := range groups {
			if o, ok := resolved.shops[g.sellerID]; ok && !o.valid {
				return fail(fmt.Errorf("%w: %s", ErrVoucherRejected, o.reason))
			}
		}
		for _, sl := range slots.shops {
			if o, ok := resolved.shops[sl.sellerID]; ok && !o.valid {
				return fail(fmt.Errorf("%w: %s", ErrVoucherRejected, o.reason))
			}
		}
		if resolved.platform.code != "" && !resolved.platform.valid {
			return fail(fmt.Errorf("%w: %s", ErrVoucherRejected, resolved.platform.reason))
		}
	}

	quoteInputs := make([]quoteGroupInput, 0, len(groups))
	for _, g := range groups {
		qg := quoteGroupInput{sellerID: g.sellerID, itemsSubtotal: g.itemsSubtotal, shopVoucherCode: g.voucherCode, shopDiscount: g.discountAmount}
		if o, ok := resolved.shops[g.sellerID]; ok {
			qg.shopVoucherCode, qg.shopDiscount = o.code, o.discount
		}
		quoteInputs = append(quoteInputs, qg)
	}
	quote := s.quoteCheckout(quoteInput{city: shippingAddr.City, platformDiscount: resolved.platform.discount, groups: quoteInputs})
	quoted := make(map[string]quoteGroup, len(quote.groups))
	for _, qg := range quote.groups {
		quoted[qg.sellerID] = qg
	}

	// Phase B — make every reservation permanent in team-domain before any order
	// row exists.
	// Flash holds are committed first: a failure here leaves no domain commit to undo.
	if err := s.commitFlashHolds(ctx, groups); err != nil {
		return fail(err)
	}
	var all []store.Reservation
	for _, g := range groups {
		all = append(all, g.reservations...)
	}
	if err := s.commitDomainReservations(ctx, all); err != nil {
		return fail(err)
	}

	if len(voucherReservationIDs) > 0 {
		if err := s.sagaRepo.RecordVoucherHolds(ctx, saga.ID, voucherReservationIDs); err != nil {
			return fail(fmt.Errorf("record voucher holds: %w", err))
		}
	}
	if err := s.bindVouchers(ctx, bindingsFor(groups, voucherReservationIDs)); err != nil {
		return fail(err)
	}

	// Phase C — place every order and bind its reservations in one transaction.
	placed := make([]store.PlacedOrder, 0, len(groups))
	var checkedOut []string
	for _, g := range groups {
		qg := quoted[g.sellerID]
		resIDs := make([]string, 0, len(g.reservations))
		for _, r := range g.reservations {
			resIDs = append(resIDs, r.ID)
		}
		var deadline time.Duration
		if paymentMethod != int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD) {
			deadline = s.paymentDeadline
		}
		placed = append(placed, store.PlacedOrder{
			PaymentDeadline: deadline,
			Order: store.Order{
				ID:              g.orderID,
				BuyerID:         buyerID,
				SellerID:        g.sellerID,
				Status:          store.OrderStatusPending,
				TotalAmount:     qg.totalAmount,
				ItemsSubtotal:   g.itemsSubtotal,
				ShippingFee:     qg.shippingFee,
				PaymentMethod:   paymentMethod,
				Currency:        "VND",
				ShippingAddress: shippingAddr,
				Items:           g.orderItems,
				VoucherCode:     qg.shopVoucherCode,
				DiscountAmount:  qg.shopDiscount + qg.platformDiscount,

				CheckoutID:             saga.ID,
				PlatformVoucherCode:    resolved.platform.code,
				PlatformDiscountAmount: qg.platformDiscount,
			},
			ReservationIDs: resIDs,
		})
		for _, it := range g.items {
			checkedOut = append(checkedOut, it.ID)
		}
	}

	created, perr := s.placer.PlaceOrders(ctx, saga.ID, placed)
	if perr != nil {
		if errors.Is(perr, store.ErrReservationLost) {
			// Definite: the transaction rolled back because a reservation (or the
			// attempt) is gone. Nothing was placed.
			return fail(fmt.Errorf("place orders: %w", perr))
		}
		// An error is not proof that nothing was written (lost commit ack, deadline):
		// find out before releasing anything.
		s.logger.ErrorContext(ctx, "order placement failed; reconciling before compensating",
			"saga_id", saga.ID, "err", perr)
		existing, outcome := s.reconcilePlacement(ctx, placed)
		switch outcome {
		case placementAbsent:
			return fail(fmt.Errorf("place orders: %w", perr))
		case placementComplete:
			s.logger.WarnContext(ctx, "placement reported an error but every order exists; treating the checkout as placed",
				"saga_id", saga.ID)
			created = existing
		default:
			return nil, fmt.Errorf("%w: %w", ErrPlacementUnknown, perr)
		}
	}

	// The orders exist; removing the checked-out items is best effort.
	s.clearCart(ctx, buyerID, checkedOut)
	return created, nil
}

// clearCart removes checked-out items on a fresh context (the orders already
// exist, so a cancelled request must not leave them in the cart).
func (s *OrderService) clearCart(ctx context.Context, buyerID string, itemIDs []string) {
	if len(itemIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.timeout)
	defer cancel()
	if err := s.cartRepo.RemoveItems(ctx, buyerID, itemIDs); err != nil {
		s.logger.ErrorContext(ctx, "failed to remove checked-out items from cart",
			"item_count", len(itemIDs),
			"err", err,
		)
	}
}

// reserveGroup persists a reservation for every item of the group BEFORE asking
// team-domain to hold its stock (AD3), recording the order items and subtotal.
func (s *OrderService) reserveGroup(ctx context.Context, g *sellerGroup, buyerID, sagaID string, expiresAt time.Time) error {
	for _, it := range g.items {
		res := store.Reservation{
			ID:        ReservationID(sagaID, it), // attempt-scoped (D7)
			SagaID:    sagaID,
			SellerID:  g.sellerID,
			BuyerID:   buyerID,
			ListingID: it.ListingID,
			VariantID: it.VariantID,
			Quantity:  it.Quantity,
			Status:    store.ReservationStatusPending,
			ExpiresAt: expiresAt,
		}
		if _, err := s.sagaRepo.CreateReservation(ctx, res); err != nil {
			return fmt.Errorf("persist reservation: %w", err)
		}
		if err := s.reserveStock(ctx, res, it.Title); err != nil {
			return err
		}
		res.Status = store.ReservationStatusReserved
		g.reservations = append(g.reservations, res)
		g.orderItems = append(g.orderItems, store.OrderItem{
			ListingID:   it.ListingID,
			VariantID:   it.VariantID,
			Title:       it.Title,
			VariantName: it.VariantName,
			Quantity:    it.Quantity,
			UnitPrice:   it.UnitPrice,
			ImageURL:    it.ImageURL,

			BundleID:       it.BundleID,
			BundleDiscount: it.BundleDiscount,
		})
		g.itemsSubtotal += it.UnitPrice*int64(it.Quantity) - it.BundleDiscount
	}
	return nil
}
