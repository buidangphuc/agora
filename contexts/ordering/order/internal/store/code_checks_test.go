package store_test

import (
	"regexp"
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func enumWords[E enumtext.Enum](zero E) []string {
	values := zero.Descriptor().Values()
	out := []string{""}
	for i := range values.Len() {
		if n := values.Get(i).Number(); n != 0 {
			out = append(out, enumtext.Of(E(n)))
		}
	}
	return out
}

func enumNumbers(d protoreflect.EnumDescriptor) []string {
	var out []string
	for i := range d.Values().Len() {
		out = append(out, strconv.Itoa(int(d.Values().Get(i).Number())))
	}
	return out
}

func numbers[T ~int32](codes ...T) []string {
	var out []string
	for _, c := range codes {
		out = append(out, strconv.Itoa(int(c)))
	}
	return out
}

func TestTheCheckListsAreTheGoLists(t *testing.T) {
	pool := pgPool(t)
	quoted, number := regexp.MustCompile(`'([^']*)'::text`), regexp.MustCompile(`\b\d+\b`)
	for name, want := range map[string]struct {
		list []string
		word bool
	}{
		"order_returns_reason_code_check":        {enumWords(orderv1.ReturnReason(0)), true},
		"order_returns_reject_code_check":        {enumWords(orderv1.ReturnRejectReason(0)), true},
		"order_undos_answer_code_check":          {enumWords(paymentv1.UndoRefusal(0)), true},
		"order_undos_goodwill_reason_check":      {enumWords(orderv1.GoodwillReason(0)), true},
		"order_undos_close_reason_check":         {enumWords(orderv1.CaseCloseReason(0)), true},
		"order_dispute_holds_staff_reason_check": {enumWords(orderv1.CaseCloseReason(0)), true},
		"orders_cancel_reason_check":             {enumNumbers(orderv1.CancelReason(0).Descriptor()), false},
		"orders_payment_method_check":            {enumNumbers(paymentv1.PaymentMethod(0).Descriptor()), false},
		"orders_voucher_settle_state_check":      {numbers(store.VoucherSettleNone, store.VoucherSettleCommit, store.VoucherSettleRelease), false},
		"order_returns_status_check": {numbers(store.ReturnStatusPending, store.ReturnStatusApproved, store.ReturnStatusRejected,
			store.ReturnStatusRefundDecided, store.ReturnStatusClosed), false},
		"order_sagas_status_check": {numbers(store.SagaStatusPending, store.SagaStatusCompleted, store.SagaStatusCompensated, store.SagaStatusFailed), false},
		"order_reservations_status_check": {numbers(store.ReservationStatusPending, store.ReservationStatusReserved, store.ReservationStatusCommitted,
			store.ReservationStatusReleased, store.ReservationStatusReleaseFailed, store.ReservationStatusFailed, store.ReservationStatusWrittenOff), false},
	} {
		var def string
		if err := pool.QueryRow(t.Context(), `SELECT COALESCE(max(pg_get_constraintdef(oid)), '') FROM pg_constraint
			WHERE connamespace = current_schema()::regnamespace AND conname = $1`, name).Scan(&def); err != nil {
			t.Fatal(err)
		}
		var got []string
		if want.word {
			for _, m := range quoted.FindAllStringSubmatch(def, -1) {
				got = append(got, m[1])
			}
		} else {
			got = number.FindAllString(def, -1)
		}
		slices.Sort(got)
		slices.Sort(want.list)
		if !slices.Equal(got, want.list) {
			t.Errorf("%s = %v (%s), want %v", name, got, def, want.list)
		}
	}
	insertPlainOrder(t, pool, "o1")
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET cancel_reason = 99 WHERE id = 'o1'`); err == nil {
		t.Error("a cancel reason outside the list was accepted")
	}
}
