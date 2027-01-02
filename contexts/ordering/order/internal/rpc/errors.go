package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

const (
	errorDomain = "order"

	reasonStatusNotAllowed   = "ORDER_STATUS_NOT_ALLOWED"
	reasonVoucherRejected    = "VOUCHER_REJECTED"
	reasonVoucherCombination = "VOUCHER_COMBINATION_INVALID"
	reasonBundleUnavailable  = "BUNDLE_UNAVAILABLE"
)

var (
	errQueryTooLong         = errors.New("query is too long")
	errNoteTooLong          = errors.New("the note is too long")
	errCheckoutDisabled     = errors.New("checkout is temporarily unavailable")
	errVoucherFieldsMixed   = errors.New("voucher_code and platform_voucher_code cannot be combined")
	errShopVoucherPerSeller = errors.New("only one shop voucher per seller")
	errVoucherCodeRepeated  = errors.New("a voucher code can be used only once")
	errXuAmountNegative     = errors.New("xu_amount must not be negative")
	errMethodNotForClients  = errors.New("payment_method must be a method the buyer can choose")
)

func refusal(target error, code codes.Code, message, reason string) grpcx.Rule {
	return grpcx.Rule{Target: target, Code: code, Message: message, Reason: reason, Domain: errorDomain}
}

func statusRefusal(message string) grpcx.Rule {
	return refusal(order.ErrInvalidStatus, codes.FailedPrecondition, message, reasonStatusNotAllowed)
}

func voucherRefusal(err error) grpcx.Rule {
	rule := refusal(order.ErrVoucherRejected, codes.FailedPrecondition, err.Error(), reasonVoucherRejected)
	var rejected *order.VoucherRejectedError
	if errors.As(err, &rejected) {
		rule.Metadata = map[string]string{"voucher_refusal": rejected.Refusal.String()}
	}
	return rule
}

func limited(rule grpcx.Rule, limit int) grpcx.Rule {
	rule.Metadata = map[string]string{"max": strconv.Itoa(limit)}
	return rule
}

func noteTooLongRefusal(message string, limit int) grpcx.Rule {
	return limited(refusal(errNoteTooLong, codes.InvalidArgument, message, "NOTE_TOO_LONG"), limit)
}

func bundleStockRefusal(err error) grpcx.Rule {
	rule := refusal(order.ErrBundleOutOfStock, codes.FailedPrecondition, "", "BUNDLE_OUT_OF_STOCK")
	var short *order.BundleStockError
	if errors.As(err, &short) {
		rule.Metadata = map[string]string{"quantity_left": strconv.FormatInt(int64(short.Left), 10)}
	}
	return rule
}

func bundleQuantityRefusal() grpcx.Rule {
	rule := refusal(order.ErrBundleQuantity, codes.InvalidArgument, "", "BUNDLE_QUANTITY_INVALID")
	rule.Metadata = map[string]string{"min": "1", "max": strconv.Itoa(order.MaxBundleQuantity)}
	return rule
}

func returnWindowRefusal(err error) grpcx.Rule {
	rule := refusal(order.ErrReturnWindowClosed, codes.FailedPrecondition, "", "RETURN_WINDOW_CLOSED")
	var closed *order.ReturnWindowError
	if errors.As(err, &closed) {
		rule.Metadata = map[string]string{"window_seconds": strconv.FormatInt(int64(closed.Window/time.Second), 10)}
		if closed.EndsAt != nil {
			rule.Metadata["ends_at"] = closed.EndsAt.UTC().Format(time.RFC3339)
		}
	}
	return rule
}

func claimAboveRefusal(err error) grpcx.Rule {
	rule := refusal(order.ErrInvalidRefundAmount, codes.InvalidArgument, "", "REFUND_AMOUNT_INVALID")
	var above *store.ClaimAboveError
	if errors.As(err, &above) {
		rule.Metadata = map[string]string{"amount_left": strconv.FormatInt(above.Left, 10)}
	}
	return rule
}

func buyerLimitRefusal(err error) grpcx.Rule {
	rule := refusal(order.ErrFlashBuyerLimit, codes.FailedPrecondition, "", "FLASH_BUYER_LIMIT")
	var limit *order.FlashBuyerLimitError
	if errors.As(err, &limit) && limit.Known {
		rule.Metadata = map[string]string{"allowed": strconv.FormatInt(limit.Allowed, 10)}
	}
	return rule
}

func aboveRestRefusal(err error) grpcx.Rule {
	rule := refusal(store.ErrRefundAboveRest, codes.FailedPrecondition, "", "REFUND_ABOVE_REST")
	var left *store.GoodwillLeft
	if errors.As(err, &left) {
		rule.Metadata = map[string]string{"goods_left": strconv.FormatInt(left.Goods, 10), "shipping_left": strconv.FormatInt(left.Shipping, 10)}
	}
	return rule
}

func unitsTakenRefusal(err error) grpcx.Rule {
	rule := refusal(store.ErrReturnUnitsTaken, codes.FailedPrecondition, "", "RETURN_UNITS_TAKEN")
	var taken *store.UnitsTaken
	if errors.As(err, &taken) {
		rule.Metadata = map[string]string{"order_item_id": taken.ItemID, "quantity_left": strconv.FormatInt(int64(taken.Left), 10)}
	}
	return rule
}

func variantRefusal(err error, rule grpcx.Rule) grpcx.Rule {
	var line *order.VariantError
	if errors.As(err, &line) {
		rule.Metadata = map[string]string{"listing_id": line.ListingID}
		if line.ItemID != "" {
			rule.Metadata["cart_item_id"] = line.ItemID
		}
	}
	return rule
}

func errorRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: store.ErrOrderNotFound, Code: codes.NotFound, Message: "order not found"},
		{Target: store.ErrReturnNotFound, Code: codes.NotFound, Message: "return request not found"},
		{Target: store.ErrUndoNotFound, Code: codes.NotFound, Message: "undo not found"},
		refusal(store.ErrUndoNotRepeatable, codes.FailedPrecondition, "", "UNDO_NOT_REPEATABLE"),
		refusal(store.ErrDuplicateTrackingCode, codes.AlreadyExists, "", "TRACKING_CODE_IN_USE"),
		refusal(order.ErrShipFromUnknown, codes.FailedPrecondition, "", "SHIP_FROM_UNKNOWN"),
		refusal(store.ErrOrderNotDelivered, codes.FailedPrecondition, "", "ORDER_NOT_DELIVERED"),

		refusal(errCheckoutDisabled, codes.FailedPrecondition, "", "CHECKOUT_DISABLED"),
		refusal(errVoucherFieldsMixed, codes.InvalidArgument, "", reasonVoucherCombination),
		refusal(errShopVoucherPerSeller, codes.InvalidArgument, "", "SHOP_VOUCHER_PER_SELLER"),
		refusal(errVoucherCodeRepeated, codes.InvalidArgument, "", "VOUCHER_CODE_REPEATED"),
		limited(refusal(errQueryTooLong, codes.InvalidArgument, "", "QUERY_TOO_LONG"), maxSellerOrdersQueryRunes),
		limited(refusal(store.ErrClaimNoteTooLong, codes.InvalidArgument, store.ErrClaimNoteTooLong.Error(), "NOTE_TOO_LONG"), store.MaxClaimNote),
		limited(refusal(store.ErrClaimTooManyLines, codes.InvalidArgument, store.ErrClaimTooManyLines.Error(), "TOO_MANY_LINES"), store.MaxClaimLines),
		{Target: errXuAmountNegative, Code: codes.InvalidArgument},
		{Target: errMethodNotForClients, Code: codes.InvalidArgument},
		refusal(order.ErrXuFirstPurchaseNeeded, codes.FailedPrecondition, "", "XU_FIRST_PURCHASE_NEEDED"),
		refusal(order.ErrXuShort, codes.FailedPrecondition, "", "XU_SHORT"),
		refusal(order.ErrXuAmountChanged, codes.FailedPrecondition, "the amount to pay has changed", "XU_AMOUNT_CHANGED"),
		refusal(order.ErrEmptyCart, codes.FailedPrecondition, "", "CART_EMPTY"),
		refusal(order.ErrSelfPurchase, codes.FailedPrecondition, "", "OWN_LISTING"),
		refusal(order.ErrAddressNotFound, codes.FailedPrecondition, "", "ADDRESS_NOT_FOUND"),
		refusal(order.ErrAddressChanged, codes.FailedPrecondition, "", "ADDRESS_CHANGED"),
		refusal(order.ErrAddressUnavailable, codes.Unavailable, "", "ADDRESS_UNAVAILABLE"),
		refusal(order.ErrPriceChanged, codes.FailedPrecondition, "", "PRICE_CHANGED"),
		refusal(order.ErrPromotionUnavailable, codes.Unavailable, "promotion service unavailable; please retry", "PROMOTION_UNAVAILABLE"),
		refusal(order.ErrInsufficientStock, codes.ResourceExhausted, "stock reservation failed: insufficient stock", "OUT_OF_STOCK"),
		refusal(order.ErrCheckoutInProgress, codes.Aborted, "", "CHECKOUT_IN_PROGRESS"),
		refusal(order.ErrReservationLost, codes.FailedPrecondition, "item no longer reserved; please retry checkout", "RESERVATION_LOST"),

		refusal(order.ErrListingNotFound, codes.NotFound, "not found", "LISTING_NOT_FOUND"),
		refusal(store.ErrCartItemNotFound, codes.NotFound, "", "CART_ITEM_NOT_FOUND"),
		refusal(order.ErrBundleNotFound, codes.NotFound, "", "BUNDLE_NOT_FOUND"),

		refusal(order.ErrOrderCannotBeReturned, codes.FailedPrecondition, "order cannot be returned in its current status", "ORDER_NOT_RETURNABLE"),
		refusal(order.ErrNothingToReturn, codes.FailedPrecondition, "", "NOTHING_TO_RETURN"),
		refusal(order.ErrInvalidReturnStatus, codes.FailedPrecondition, "", "RETURN_STATUS_NOT_ALLOWED"),
		refusal(store.ErrOrderCancelled, codes.FailedPrecondition, "", "RETURN_ORDER_CANCELLED"),
		{Target: store.ErrCodFlagNotFound, Code: codes.NotFound, Message: "seller flag not found"},
		refusal(store.ErrCodFlagNotOpen, codes.FailedPrecondition, "", "COD_FLAG_NOT_OPEN"),
		{Target: order.ErrInvalidCodFlagCursor, Code: codes.InvalidArgument},
		refusal(store.ErrOrderNotRefundable, codes.FailedPrecondition, "", "ORDER_NOT_REFUNDABLE"),
		refusal(store.ErrCancelInstead, codes.FailedPrecondition, "", "CANCEL_ORDER_INSTEAD"),
		refusal(store.ErrRefundIDTaken, codes.AlreadyExists, "", "REFUND_ID_TAKEN"),
		refusal(store.ErrClaimedWithoutGoods, codes.FailedPrecondition, "", "CLAIMED_WITHOUT_GOODS"),
		refusal(store.ErrRequestKeyTaken, codes.AlreadyExists, "", "REQUEST_KEY_TAKEN"),
		refusal(store.ErrGoodsBackRecorded, codes.FailedPrecondition, "", "GOODS_BACK_RECORDED"),
		refusal(store.ErrDisputeNotAllowed, codes.FailedPrecondition, "", "DISPUTE_NOT_ALLOWED"),
		refusal(store.ErrDisputeOpen, codes.AlreadyExists, "", "DISPUTE_OPEN"),
		refusal(store.ErrHoldNotClosable, codes.FailedPrecondition, "", "DISPUTE_HOLD_NOT_CLOSABLE"),
		{Target: store.ErrDisputeIDTaken, Code: codes.InvalidArgument},
	}
}

func fail(ctx context.Context, logger *slog.Logger, err error, first ...grpcx.Rule) error {
	table, terr := grpcx.NewErrorTable(append(append(first, buyerLimitRefusal(err), aboveRestRefusal(err), unitsTakenRefusal(err), returnWindowRefusal(err), claimAboveRefusal(err),
		bundleStockRefusal(err), bundleQuantityRefusal(),
		variantRefusal(err, refusal(order.ErrVariantRequired, codes.InvalidArgument, "", "VARIANT_REQUIRED")),
		variantRefusal(err, refusal(order.ErrVariantUnknown, codes.InvalidArgument, "", "VARIANT_UNKNOWN"))), errorRules()...)...)
	if terr != nil {
		err = errors.Join(terr, err)
	}
	return grpcx.Status(ctx, logger, err, table)
}
