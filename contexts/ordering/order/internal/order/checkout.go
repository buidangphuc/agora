package order

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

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

	if cfg.xuAmount > 0 {
		if err := s.requireFirstPurchase(ctx, buyerID); err != nil {
			return abandon(err)
		}
	}
	itemsToCheckout, flash, err := s.selectForCheckout(ctx, buyerID, targetItemIDs)
	if err != nil {
		return abandon(err)
	}
	for _, it := range itemsToCheckout {
		if it.ShopID == "" || it.ShipFromProvince == 0 {
			return abandon(ErrShipFromUnknown)
		}
	}

	if !keyed {
		// One durable saga header per checkout attempt (AD3).
		sg, _, err := s.sagaRepo.CreateSaga(ctx, store.Saga{BuyerID: buyerID})
		if err != nil {
			return nil, fmt.Errorf("create saga: %w", err)
		}
		saga = sg
	}
	slots := cfg.vouchers
	if voucherCode != "" {
		if slots == nil {
			slots = &voucherSlots{}
		}
		slots.legacyCode = voucherCode
	}
	if paymentMethod <= 0 {
		paymentMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)
	}
	return s.runCheckout(ctx, &checkoutState{
		sagaID:        saga.ID,
		keyed:         keyed,
		buyerID:       buyerID,
		address:       shippingAddr,
		paymentMethod: paymentMethod,
		slots:         slots,
		flash:         flash,
		expiresAt:     time.Now().Add(s.reservationTTL),
		groups:        groupBySeller(itemsToCheckout),
		xuAmount:      cfg.xuAmount,
		expectedTotal: cfg.expectedTotal,
	})
}

func (s *OrderService) selectForCheckout(ctx context.Context, buyerID string, itemIDs []string) ([]store.CartItem, map[string]flashLine, error) {
	cartItems, err := s.cartRepo.GetCart(ctx, buyerID)
	if err != nil {
		return nil, nil, fmt.Errorf("get cart: %w", err)
	}
	items := selectItems(cartItems, itemIDs)
	if len(items) == 0 {
		return nil, nil, ErrEmptyCart
	}
	// A buyer may not buy their own listing: reject the whole checkout before any
	// stock or voucher is reserved.
	for _, it := range items {
		if it.SellerID != "" && it.SellerID == buyerID {
			return nil, nil, ErrSelfPurchase
		}
	}
	// Price pre-check (before any saga/stock/voucher): see precheckPrices.
	flash, err := s.precheckPrices(ctx, buyerID, items)
	if err != nil {
		return nil, nil, err
	}
	return items, flash, nil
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

	reservations  []store.Reservation
	flashHolds    []flashHold
	orderItems    []store.OrderItem
	itemsSubtotal int64
}

func (g *sellerGroup) shopID() string {
	for _, it := range g.items {
		if it.ShopID != "" {
			return it.ShopID
		}
	}
	return ""
}

func (g *sellerGroup) shipFrom() identityv1.Province {
	for _, it := range g.items {
		if it.ShipFromProvince != 0 {
			return identityv1.Province(it.ShipFromProvince)
		}
	}
	return identityv1.Province_PROVINCE_UNSPECIFIED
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

type checkoutState struct {
	sagaID        string
	keyed         bool
	buyerID       string
	address       store.Address
	paymentMethod int32
	slots         *voucherSlots
	flash         map[string]flashLine
	expiresAt     time.Time
	xuAmount      int64
	expectedTotal *int64

	groups       []*sellerGroup
	voucherHolds []string
	resolved     resolvedVouchers
	quoted       map[string]quoteGroup
	xuHeld       bool
	created      []store.Order
}

type checkoutStep struct {
	name string
	run  func(*OrderService, context.Context, *checkoutState) error
}

var checkoutSteps = []checkoutStep{
	{"reserve_groups", (*OrderService).reserveGroups},
	{"resolve_vouchers", (*OrderService).resolveCheckoutVouchers},
	{"quote", (*OrderService).quoteGroups},
	{"hold_xu", (*OrderService).holdCheckoutXu},
	{"record_flash_holds", (*OrderService).recordCheckoutFlashHolds},
	{"commit_flash", (*OrderService).commitCheckoutFlash},
	{"commit_stock", (*OrderService).commitCheckoutStock},
	{"record_voucher_holds", (*OrderService).recordCheckoutVoucherHolds},
	{"bind_vouchers", (*OrderService).bindCheckoutVouchers},
	{"bind_xu", (*OrderService).bindCheckoutXu},
	{"place_orders", (*OrderService).placeOrders},
}

// runCheckout turns the selected cart items into orders, all of them or none
// (design D6):
//
//	A. reserve every item of every seller group (sorted), then the voucher holds;
//	B. commit every reservation in the listing service, so its TTL sweep can no longer
//	   restore the stock of an order about to exist;
//	C. place every order and bind its reservations in one order_db transaction
//	   (OrderPlacer), which also completes the saga.
//
// Any failure in A or B, or a definite failure in C, compensates every hold of the
// attempt. An ambiguous C error is reconciled by looking the pre-generated order
// ids up before anything is released.
func (s *OrderService) runCheckout(ctx context.Context, c *checkoutState) ([]store.Order, error) {
	for _, step := range checkoutSteps {
		err := step.run(s, ctx, c)
		if err == nil {
			continue
		}
		s.logger.WarnContext(ctx, "checkout step failed", "saga_id", c.sagaID, "step", step.name, "err", err)
		if !errors.Is(err, ErrPlacementUnknown) {
			flash := s.releaseFlashHolds(ctx, c.sagaID, c.groups)
			s.failAndCompensate(ctx, c.sagaID, c.keyed, c.xuHeld, flash, c.voucherHolds...)
		}
		return nil, err
	}
	s.clearCart(ctx, c.buyerID, c.itemIDs())
	return c.created, nil
}

func (s *OrderService) reserveGroups(ctx context.Context, c *checkoutState) error {
	for _, g := range c.groups {
		if err := s.reserveGroup(ctx, g, c.buyerID, c.sagaID, c.expiresAt); err != nil {
			return err
		}
		if s.orderFlash == nil {
			continue
		}
		for _, it := range g.items {
			if fl, ok := c.flash[it.ID]; ok {
				if err := s.holdFlashLine(ctx, c.buyerID, g, it, fl); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *OrderService) resolveCheckoutVouchers(ctx context.Context, c *checkoutState) error {
	if c.slots == nil {
		return nil
	}
	inputs := make([]quoteGroupInput, 0, len(c.groups))
	orderIDs := make(map[string]string, len(c.groups))
	for _, g := range c.groups {
		inputs = append(inputs, quoteGroupInput{sellerID: g.sellerID, itemsSubtotal: g.itemsSubtotal})
		orderIDs[g.sellerID] = g.orderID
	}
	resolved, err := s.resolveVouchers(ctx, voucherResolveInput{
		buyerID:               c.buyerID,
		groups:                inputs,
		slots:                 *c.slots,
		platformReservationID: "platform:" + c.sagaID,
		shopReservationID:     func(sellerID string) string { return orderIDs[sellerID] },
	})
	c.resolved = resolved
	c.voucherHolds = append(c.voucherHolds, resolved.holds...)
	if err != nil {
		return err
	}
	return c.refusedVoucher()
}

func (c *checkoutState) refusedVoucher() error {
	sellers := make([]string, 0, len(c.groups)+len(c.slots.shops))
	for _, g := range c.groups {
		sellers = append(sellers, g.sellerID)
	}
	for _, sl := range c.slots.shops {
		sellers = append(sellers, sl.sellerID)
	}
	for _, id := range sellers {
		if o, ok := c.resolved.shops[id]; ok && !o.valid {
			return voucherRejected(o.refusal)
		}
	}
	if p := c.resolved.platform; p.code != "" && !p.valid {
		return voucherRejected(p.refusal)
	}
	return nil
}

func (s *OrderService) quoteGroups(_ context.Context, c *checkoutState) error {
	inputs := make([]quoteGroupInput, 0, len(c.groups))
	for _, g := range c.groups {
		in := quoteGroupInput{sellerID: g.sellerID, shipFrom: g.shipFrom(), itemsSubtotal: g.itemsSubtotal}
		if o, ok := c.resolved.shops[g.sellerID]; ok {
			in.shopVoucherCode, in.shopDiscount = o.code, o.discount
		}
		inputs = append(inputs, in)
	}
	in := quoteInput{province: identityv1.Province(c.address.Province), platformDiscount: c.resolved.platform.discount, groups: inputs}
	quote := s.quoteCheckout(in)
	if c.xuAmount > quote.totalAmount {
		return fmt.Errorf("%w: more xu than the orders cost", ErrXuAmountChanged)
	}
	if in.xuAmount = c.xuAmount; in.xuAmount > 0 {
		quote = s.quoteCheckout(in)
	}
	if c.expectedTotal != nil && *c.expectedTotal != quote.totalAmount {
		return fmt.Errorf("%w: another total than the buyer was shown", ErrXuAmountChanged)
	}
	c.quoted = make(map[string]quoteGroup, len(quote.groups))
	for _, g := range quote.groups {
		c.quoted[g.sellerID] = g
	}
	return nil
}

func (s *OrderService) recordCheckoutFlashHolds(ctx context.Context, c *checkoutState) error {
	ids := flashHoldIDs(c.groups)
	if len(ids) == 0 {
		return nil
	}
	if err := s.sagaRepo.RecordFlashHolds(ctx, c.sagaID, ids); err != nil {
		return fmt.Errorf("record flash holds: %w", err)
	}
	return nil
}

func (s *OrderService) commitCheckoutFlash(ctx context.Context, c *checkoutState) error {
	return s.commitFlashHolds(ctx, c.groups)
}

func (s *OrderService) commitCheckoutStock(ctx context.Context, c *checkoutState) error {
	var all []store.Reservation
	for _, g := range c.groups {
		all = append(all, g.reservations...)
	}
	return s.commitDomainReservations(ctx, all)
}

func (s *OrderService) recordCheckoutVoucherHolds(ctx context.Context, c *checkoutState) error {
	if len(c.voucherHolds) == 0 {
		return nil
	}
	if err := s.sagaRepo.RecordVoucherHolds(ctx, c.sagaID, c.voucherHolds); err != nil {
		return fmt.Errorf("record voucher holds: %w", err)
	}
	return nil
}

func (s *OrderService) bindCheckoutVouchers(ctx context.Context, c *checkoutState) error {
	return s.bindVouchers(ctx, bindingsFor(c.groups, c.voucherHolds))
}

func (s *OrderService) placeOrders(ctx context.Context, c *checkoutState) error {
	placed := s.ordersToPlace(c)
	created, err := s.placer.PlaceOrders(ctx, c.sagaID, placed)
	if err == nil {
		c.created = created
		return nil
	}
	if errors.Is(err, store.ErrReservationLost) {
		// Definite: the transaction rolled back because a reservation (or the
		// attempt) is gone. Nothing was placed.
		return fmt.Errorf("place orders: %w", err)
	}
	// An error is not proof that nothing was written (lost commit ack, deadline):
	// find out before releasing anything.
	s.logger.ErrorContext(ctx, "order placement failed; reconciling before compensating",
		"saga_id", c.sagaID, "err", err)
	existing, outcome := s.reconcilePlacement(ctx, placed)
	switch outcome {
	case placementAbsent:
		return fmt.Errorf("place orders: %w", err)
	case placementComplete:
		s.logger.WarnContext(ctx, "placement reported an error but every order exists; treating the checkout as placed",
			"saga_id", c.sagaID)
		c.created = existing
		return nil
	default:
		return fmt.Errorf("%w: %w", ErrPlacementUnknown, err)
	}
}

func (s *OrderService) ordersToPlace(c *checkoutState) []store.PlacedOrder {
	placed := make([]store.PlacedOrder, 0, len(c.groups))
	for _, g := range c.groups {
		qg := c.quoted[g.sellerID]
		method, deadline := s.paymentTerms(c.paymentMethod, qg.totalAmount)
		resIDs := make([]string, 0, len(g.reservations))
		for _, r := range g.reservations {
			resIDs = append(resIDs, r.ID)
		}
		estimatedDeliveryAt := qg.estimatedDeliveryAt
		placed = append(placed, store.PlacedOrder{
			PaymentDeadline: deadline,
			FlashHeld:       len(g.flashHolds) > 0,
			Order: store.Order{
				ID:              g.orderID,
				BuyerID:         c.buyerID,
				SellerID:        g.sellerID,
				ShopID:          g.shopID(),
				Status:          store.OrderStatusPending,
				TotalAmount:     qg.totalAmount,
				ItemsSubtotal:   g.itemsSubtotal,
				ShippingFee:     qg.shippingFee,
				PaymentMethod:   method,
				Currency:        "VND",
				ShippingAddress: c.address,
				Items:           g.orderItems,
				VoucherCode:     qg.shopVoucherCode,
				DiscountAmount:  qg.shopDiscount + qg.platformDiscount,

				CheckoutID:             c.sagaID,
				PlatformVoucherCode:    c.resolved.platform.code,
				PlatformDiscountAmount: qg.platformDiscount,
				XuAmount:               qg.xuAmount,

				ShipFromProvince:    int32(g.shipFrom()),
				EstimatedDeliveryAt: &estimatedDeliveryAt,
			},
			ReservationIDs: resIDs,
		})
	}
	return placed
}

func (s *OrderService) paymentTerms(chosen int32, total int64) (method int32, deadline time.Duration) {
	switch {
	case total == 0:
		return int32(paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED), s.paymentDeadline
	case chosen == int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD):
		return chosen, 0
	}
	return chosen, s.paymentDeadline
}

func (c *checkoutState) itemIDs() []string {
	var ids []string
	for _, g := range c.groups {
		for _, it := range g.items {
			ids = append(ids, it.ID)
		}
	}
	return ids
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
// the listing service to hold its stock (AD3), recording the order items and subtotal.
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
		if err := s.reserveStock(ctx, res); err != nil {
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

			ReservationID:  res.ID,
			BundleID:       it.BundleID,
			BundleDiscount: it.BundleDiscount,
		})
		g.itemsSubtotal += it.UnitPrice*int64(it.Quantity) - it.BundleDiscount
	}
	return nil
}
