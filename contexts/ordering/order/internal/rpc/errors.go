package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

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
	return refusal(order.ErrVoucherRejected, codes.FailedPrecondition, err.Error(), reasonVoucherRejected)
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

func errorRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: store.ErrOrderNotFound, Code: codes.NotFound, Message: "order not found"},
		{Target: store.ErrReturnNotFound, Code: codes.NotFound, Message: "return request not found"},
		{Target: store.ErrUndoNotFound, Code: codes.NotFound, Message: "undo not found"},
		refusal(store.ErrUndoNotRepeatable, codes.FailedPrecondition, "", "UNDO_NOT_REPEATABLE"),
		{Target: store.ErrDuplicateTrackingCode, Code: codes.AlreadyExists},
		refusal(order.ErrShipFromUnknown, codes.FailedPrecondition, "", "SHIP_FROM_UNKNOWN"),
		refusal(store.ErrOrderNotDelivered, codes.FailedPrecondition, "", "ORDER_NOT_DELIVERED"),

		refusal(errCheckoutDisabled, codes.FailedPrecondition, "", "CHECKOUT_DISABLED"),
		refusal(errVoucherFieldsMixed, codes.InvalidArgument, "", reasonVoucherCombination),
		refusal(errShopVoucherPerSeller, codes.InvalidArgument, "", reasonVoucherCombination),
		refusal(errVoucherCodeRepeated, codes.InvalidArgument, "", reasonVoucherCombination),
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

		refusal(order.ErrReturnWindowClosed, codes.FailedPrecondition, "", "RETURN_WINDOW_CLOSED"),
		refusal(order.ErrOrderCannotBeReturned, codes.FailedPrecondition, "order cannot be returned in its current status", "ORDER_NOT_RETURNABLE"),
		refusal(order.ErrNothingToReturn, codes.FailedPrecondition, "", "NOTHING_TO_RETURN"),
		refusal(order.ErrInvalidRefundAmount, codes.InvalidArgument, "", "REFUND_AMOUNT_INVALID"),
		refusal(order.ErrInvalidReturnStatus, codes.FailedPrecondition, "", "RETURN_STATUS_NOT_ALLOWED"),
		refusal(store.ErrOrderCancelled, codes.FailedPrecondition, "", "RETURN_STATUS_NOT_ALLOWED"),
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
	table, terr := grpcx.NewErrorTable(append(append(first, buyerLimitRefusal(err), aboveRestRefusal(err), unitsTakenRefusal(err)), errorRules()...)...)
	if terr != nil {
		err = errors.Join(terr, err)
	}
	return grpcx.Status(ctx, logger, err, table)
}
