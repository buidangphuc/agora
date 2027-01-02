package order

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *OrderService) resolvePreviewAddress(ctx context.Context, addressID string) (*identityv1.Address, bool, error) {
	if s.addrClient == nil {
		return nil, false, ErrAddressUnavailable
	}
	resp, err := s.addrClient.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if err != nil || resp == nil {
		return nil, false, ErrAddressUnavailable
	}
	if len(resp.GetAddresses()) == 0 && addressID == "" {
		return nil, false, nil
	}
	for _, a := range resp.GetAddresses() {
		if (addressID != "" && a.GetId() == addressID) || (addressID == "" && a.GetIsDefault()) {
			if !HasDeliveryUnits(a) {
				break
			}
			return a, true, nil
		}
	}
	return nil, false, ErrAddressNotFound
}

// PreviewCheckout quotes a checkout without reserving stock or committing anything.
// Voucher holds taken to price it live under a preview namespace and are always released.
func (s *OrderService) PreviewCheckout(ctx context.Context, buyerID, addressID string, itemIDs []string, opts ...CheckoutOption) (*orderv1.PreviewCheckoutResponse, error) {
	var cfg checkoutConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	items, _, err := s.selectForCheckout(ctx, buyerID, itemIDs)
	if err != nil {
		return nil, err
	}
	addr, quoted, err := s.resolvePreviewAddress(ctx, addressID)
	if err != nil {
		return nil, err
	}

	groups := groupBySeller(items)
	inputs := make([]quoteGroupInput, 0, len(groups))
	for _, g := range groups {
		var sub int64
		ids := make([]string, 0, len(g.items))
		for _, it := range g.items {
			sub += it.UnitPrice*int64(it.Quantity) - it.BundleDiscount
			ids = append(ids, it.ID)
		}
		inputs = append(inputs, quoteGroupInput{sellerID: g.sellerID, shipFrom: g.shipFrom(), itemIDs: ids, itemsSubtotal: sub})
	}

	var resolved resolvedVouchers
	var slots voucherSlots
	if cfg.vouchers != nil {
		slots = *cfg.vouchers
		prefix := "preview:" + buyerID + ":"
		resolved, err = s.resolveVouchers(ctx, voucherResolveInput{
			buyerID:               buyerID,
			groups:                inputs,
			slots:                 slots,
			platformReservationID: prefix + uuid.NewString(),
			shopReservationID:     func(string) string { return prefix + uuid.NewString() },
		})
		rel := context.WithoutCancel(ctx)
		for _, id := range resolved.holds {
			s.releaseVoucher(rel, id)
		}
		if err != nil {
			return nil, err
		}
	}

	for i := range inputs {
		if o, ok := resolved.shops[inputs[i].sellerID]; ok && o.valid {
			inputs[i].shopVoucherCode, inputs[i].shopDiscount = o.code, o.discount
		}
	}
	var platformDiscount int64
	if resolved.platform.valid {
		platformDiscount = resolved.platform.discount
	}
	quote := quoteInput{province: addr.GetProvince(), platformDiscount: platformDiscount, withoutShipping: !quoted, groups: inputs}
	q := s.quoteCheckout(quote)
	resp := &orderv1.PreviewCheckoutResponse{ShippingQuoted: quoted}
	resp.XuBalance, resp.XuAvailable = s.xuBalance(ctx, buyerID)
	resp.XuUsable = min(resp.XuBalance, q.totalAmount)
	switch err := s.requireFirstPurchase(ctx, buyerID); {
	case errors.Is(err, ErrXuFirstPurchaseNeeded):
		resp.XuUsable, resp.XuRefusal = 0, orderv1.CheckoutXuRefusal_CHECKOUT_XU_REFUSAL_FIRST_PURCHASE_NEEDED
	case err != nil:
		return nil, err
	}
	if quote.xuAmount = min(cfg.xuAmount, resp.XuUsable); quote.xuAmount > 0 {
		q = s.quoteCheckout(quote)
	}

	for _, g := range q.groups {
		gq := &orderv1.CheckoutGroupQuote{
			SellerId:               g.sellerID,
			ItemIds:                g.itemIDs,
			ItemsSubtotal:          g.itemsSubtotal,
			ShippingFee:            g.shippingFee,
			IsFreeShipping:         g.isFreeShipping,
			ShopVoucherCode:        g.shopVoucherCode,
			ShopDiscountAmount:     g.shopDiscount,
			PlatformDiscountAmount: g.platformDiscount,
			XuAmount:               g.xuAmount,
			TotalAmount:            g.totalAmount,
		}
		if quoted {
			gq.EstimatedDeliveryAt = timestamppb.New(g.estimatedDeliveryAt)
		}
		resp.Groups = append(resp.Groups, gq)
		resp.ItemsSubtotal += g.itemsSubtotal
		resp.ShippingFee += g.shippingFee
		resp.DiscountAmount += g.shopDiscount + g.platformDiscount
		resp.XuAmount += g.xuAmount
		resp.TotalAmount += g.totalAmount
	}
	for _, sl := range slots.shops {
		if o, ok := resolved.shops[sl.sellerID]; ok {
			resp.Vouchers = append(resp.Vouchers, &orderv1.VoucherQuote{
				Code: o.code, Scope: orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_SHOP,
				SellerId: sl.sellerID, Valid: o.valid, Refusal: o.refusal, DiscountAmount: o.discount, MinSpend: o.minSpend,
			})
		}
	}
	if o := resolved.platform; o.code != "" {
		resp.Vouchers = append(resp.Vouchers, &orderv1.VoucherQuote{
			Code: o.code, Scope: orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_PLATFORM,
			Valid: o.valid, Refusal: o.refusal, DiscountAmount: o.discount, MinSpend: o.minSpend,
		})
	}
	if quoted {
		resp.ShippingAddress = proto.Clone(addr).(*identityv1.Address)
	}
	return resp, nil
}
