package store

import (
	"fmt"
	"strconv"
	"strings"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const salesCounted, salesReversed = "counted", "reversed"

var (
	unshippedStatuses  = []OrderStatus{OrderStatusPending, OrderStatusPaid}
	openOrderStatuses  = []OrderStatus{OrderStatusPending, OrderStatusPaid, OrderStatusShipped}
	handedOverStatuses = []OrderStatus{OrderStatusShipped, OrderStatusCompleted}
	openClaimStatuses  = []ReturnStatus{ReturnStatusPending, ReturnStatusApproved}
	endedSagaStatuses  = []SagaStatus{SagaStatusCompensated, SagaStatusFailed}
	cashMethods        = []int32{int32(paymentv1.PaymentMethod_PAYMENT_METHOD_UNSPECIFIED), CodPaymentMethod}

	cashDoneState = enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
	bornByAgora   = enumtext.Of(orderv1.UndoBearer_UNDO_BEARER_AGORA)
)

func codeInts[T ~int32](codes []T) []int32 {
	out := make([]int32, len(codes))
	for i, c := range codes {
		out[i] = int32(c)
	}
	return out
}

func sqlNumbers[T ~int32](codes []T) string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = strconv.Itoa(int(c))
	}
	return strings.Join(out, ", ")
}

func sqlWords(words []string) string {
	return "'" + strings.Join(words, "', '") + "'"
}

var moveOrderSQL = fmt.Sprintf(`UPDATE orders SET status = $2, updated_at = now(),
			tracking_number = CASE WHEN $4 <> '' THEN $4 ELSE tracking_number END,
			paid_at = CASE WHEN $2 = %[2]d THEN now() ELSE paid_at END,
			cancel_reason = CASE WHEN $2 = %[5]d THEN $5::int ELSE cancel_reason END,
			ship_by = CASE WHEN $2 = %[2]d THEN now() + make_interval(secs => $6::float8) ELSE ship_by END,
			shipped_at = CASE WHEN $2 = %[3]d THEN now() ELSE shipped_at END,
			auto_complete_at = CASE WHEN $2 IN (%[6]s) THEN NULL ELSE auto_complete_at END,
			completed_at = CASE WHEN $2 = %[4]d THEN now() ELSE completed_at END,
			return_window_ends_at = CASE WHEN $2 = %[4]d THEN now() + make_interval(secs => $7::float8) ELSE return_window_ends_at END,
			voucher_settle_state = CASE
				WHEN COALESCE(voucher_code, '') = '' AND COALESCE(platform_voucher_code, '') = '' THEN voucher_settle_state
				WHEN $2 = %[2]d THEN %[9]d
				WHEN $2 = %[4]d AND payment_method IN (%[7]s) THEN %[9]d
				WHEN $2 = %[5]d THEN %[10]d
				ELSE voucher_settle_state END,
			flash_release_owed = flash_release_owed OR ($2 = %[5]d AND flash_held IS DISTINCT FROM false)
		WHERE id = $1 AND status = ANY($3)
		  AND NOT ($2 = %[3]d AND status = %[1]d AND payment_method NOT IN (%[7]s))
		  AND NOT ($2 = %[4]d AND delivered_at IS NULL)
		  AND NOT ($2 = %[5]d AND status = %[3]d AND delivered_at IS NOT NULL)
		  AND ($8::text = '' OR tracking_number = $8)
		  AND NOT ($2 = %[5]d AND $5::int = %[8]d AND status = %[3]d
		           AND COALESCE(shipped_at, updated_at) >= now() - make_interval(secs => $9::float8))
		RETURNING `,
	OrderStatusPending, OrderStatusPaid, OrderStatusShipped, OrderStatusCompleted, OrderStatusCancelled,
	sqlNumbers(handedOverStatuses), sqlNumbers(cashMethods), int32(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL),
	VoucherSettleCommit, VoucherSettleRelease) + orderColumns
