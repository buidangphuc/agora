package paymentv1_test

import (
	"regexp"
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var sellerMoneyCalls = []string{"CreateAdjustment", "ListAdjustments", "ListReconciliationItems", "ListSellerDebts", "GetOrderStatement"}

var regexpTyped = regexp.MustCompile(`note|reason_text|bank|comment`)

func smMessage(t *testing.T, name string) protoreflect.MessageDescriptor {
	t.Helper()
	m := paymentv1.File_platform_payment_v1_payment_proto.Messages().ByName(protoreflect.Name(name))
	if m == nil {
		t.Errorf("%s is missing", name)
	}
	return m
}

func smExact(t *testing.T, message string, want map[int]string) {
	t.Helper()
	umShape(t, message, umFields(t, message), want)
}

func smAdded(t *testing.T, message string, want map[int]string) {
	t.Helper()
	got := umFields(t, message)
	for number, field := range want {
		if got[number] != field {
			t.Errorf("%s %d is %q, want %q", message, number, got[number], field)
		}
	}
}

func TestThePayoutStatesHaveFixedNamesAndNumbers(t *testing.T) {
	umShape(t, "PayoutStatus", umValues(t, "PayoutStatus", "PAYOUT_STATUS_"),
		map[int]string{0: "UNSPECIFIED", 1: "PENDING", 2: "PROCESSING", 3: "COMPLETED", 4: "REJECTED", 20: "FAILED"})
	umShape(t, "PayoutOutcome", umValues(t, "PayoutOutcome", "PAYOUT_OUTCOME_"),
		map[int]string{0: "UNSPECIFIED", 1: "COMPLETED", 2: "REJECTED", 20: "APPROVED", 21: "FAILED"})
	umShape(t, "PayoutFailure", umValues(t, "PayoutFailure", "PAYOUT_FAILURE_"),
		umNumbered("UNSPECIFIED", "ACCOUNT_NOT_FOUND", "ACCOUNT_CLOSED", "NAME_MISMATCH", "BANK_REFUSED", "NOT_SENT", "RETURNED_BY_BANK"))
	umShape(t, "PayoutRejectReason", umValues(t, "PayoutRejectReason", "PAYOUT_REJECT_REASON_"),
		umNumbered("UNSPECIFIED", "WRONG_ACCOUNT", "NOT_COVERED", "UNDER_REVIEW", "ON_REQUEST", "OTHER"))
	smAdded(t, "PayoutRequest", map[int]string{
		20: "string transfer_code", 21: "PayoutFailure failure", 22: "PayoutRejectReason reject_reason",
		23: "Timestamp approved_at", 24: "Timestamp paid_at", 25: "bool account_erased", 26: "bool unclaimed",
	})
	smAdded(t, "ResolvePayoutRequest", map[int]string{21: "PayoutFailure failure", 22: "PayoutRejectReason reject_reason"})
	smAdded(t, "ListPayoutsRequest", map[int]string{20: "string transfer_code", 21: "bool unclaimed"})
	smAdded(t, "PayoutQueueRow", map[int]string{20: "bool can_approve", 21: "bool money_short"})
}

func TestTheCallsOfTheSellersMoneyHaveFixedShapes(t *testing.T) {
	umShape(t, "AdjustmentReason", umValues(t, "AdjustmentReason", "ADJUSTMENT_REASON_"),
		umNumbered("UNSPECIFIED", "WRONG_BOOKING", "DEBT_REPAID", "DEBT_WRITTEN_OFF"))
	umShape(t, "SellerDebtCause", umValues(t, "SellerDebtCause", "SELLER_DEBT_CAUSE_"),
		umNumbered("UNSPECIFIED", "REFUND", "CORRECTION"))
	umShape(t, "ReconciliationRule", umValues(t, "ReconciliationRule", "RECONCILIATION_RULE_"),
		umNumbered("UNSPECIFIED", "SETTLEMENT_ENTRY", "COD_SHARE", "UNDO_BATCH", "ORDER_ZERO", "PAYOUT_ENTRY"))
	wallet := umValues(t, "WalletTransactionType", "WALLET_TRANSACTION_TYPE_")
	for number, name := range map[int]string{20: "ADJUSTMENT", 21: "DEBT_REPAID", 22: "DEBT_WRITTEN_OFF"} {
		if wallet[number] != name {
			t.Errorf("WalletTransactionType %d is %q, want %q", number, wallet[number], name)
		}
	}
	if got := umValues(t, "WalletEntryStatus", "WALLET_ENTRY_STATUS_")[20]; got != "FAILED" {
		t.Errorf("WalletEntryStatus 20 is %q, want FAILED", got)
	}

	smAdded(t, "WalletEntry", map[int]string{20: "string batch_id", 21: "string order_id", 22: "int64 batch_amount"})
	smExact(t, "WalletDebt", map[int]string{1: "SellerDebtCause cause", 2: "string order_id", 3: "Timestamp opened_at"})
	smAdded(t, "GetWalletBalanceResponse", map[int]string{20: "WalletDebt debt"})
	if got := umFields(t, "GetWalletBalanceResponse")[4]; got != "" && got != "int64 held_for_rulings" {
		t.Errorf("GetWalletBalanceResponse 4 is %q, which step M7 owns", got)
	}
	smExact(t, "SellerDebt", map[int]string{
		1: "string id", 2: "string seller_id", 3: "int64 amount", 4: "int64 peak_amount", 5: "SellerDebtCause cause",
		6: "string order_id", 7: "Timestamp opened_at", 8: "int64 open_payouts",
	})
	smExact(t, "ListSellerDebtsRequest", map[int]string{1: "PageRequest page"})
	smExact(t, "ListSellerDebtsResponse", map[int]string{1: "SellerDebt debts", 2: "PageResponse page"})
	smExact(t, "ReconciliationItem", map[int]string{1: "ReconciliationRule rule", 2: "string subject_id"})
	smExact(t, "Adjustment", map[int]string{
		1: "string id", 2: "string seller_id", 3: "string order_id", 4: "int64 amount", 5: "AdjustmentReason reason",
		6: "string corrects_batch_id", 7: "ReconciliationItem item", 8: "Timestamp created_at",
	})
	smExact(t, "CreateAdjustmentRequest", map[int]string{
		1: "string seller_id", 2: "int64 amount", 3: "AdjustmentReason reason", 4: "string idempotency_key",
		5: "string corrects_batch_id", 6: "ReconciliationItem item", 7: "int64 expected_balance", 8: "ReconciliationItem also_settles",
	})
	smExact(t, "CreateAdjustmentResponse", map[int]string{1: "Adjustment adjustment", 2: "bool already_booked", 3: "ReconciliationItem settled_items"})
	smExact(t, "ListAdjustmentsRequest", map[int]string{1: "string seller_id", 2: "PageRequest page"})
	smExact(t, "ListAdjustmentsResponse", map[int]string{1: "Adjustment adjustments", 2: "PageResponse page"})
	smExact(t, "OpenReconciliationItem", map[int]string{
		1: "ReconciliationItem item", 2: "string seller_id", 3: "string order_id", 4: "int64 proposed_amount",
		5: "bool booking_missing", 6: "bool compare_again", 7: "Timestamp first_seen", 8: "bool account_erased", 9: "bool other_item_first",
	})
	smExact(t, "ListReconciliationItemsRequest", map[int]string{1: "string seller_id", 2: "string order_id", 3: "PageRequest page"})
	smExact(t, "ListReconciliationItemsResponse", map[int]string{1: "OpenReconciliationItem items", 2: "PageResponse page"})
	smExact(t, "GetOrderStatementRequest", map[int]string{1: "string order_id"})
	smExact(t, "GetOrderStatementResponse", map[int]string{
		1: "string order_id", 2: "string seller_id", 3: "WalletEntry entries", 4: "StatementTotal totals", 5: "int64 net",
		6: "int32 commission_rate_bps", 7: "int64 xu_credited", 8: "Timestamp released_at", 9: "StatementCash cash", 10: "string other_seller_ids",
	})
	smExact(t, "StatementTotal", map[int]string{1: "WalletTransactionType type", 2: "int64 amount"})
	smExact(t, "StatementCash", map[int]string{1: "int64 received", 2: "int64 given_back"})

	for message, repeated := range map[string][]string{
		"ListSellerDebtsResponse": {"debts"}, "CreateAdjustmentRequest": {"also_settles"}, "CreateAdjustmentResponse": {"settled_items"},
		"ListAdjustmentsResponse": {"adjustments"}, "ListReconciliationItemsResponse": {"items"},
		"GetOrderStatementResponse": {"entries", "totals", "other_seller_ids"},
	} {
		m := smMessage(t, message)
		if m == nil {
			continue
		}
		var got []string
		for i := range m.Fields().Len() {
			if f := m.Fields().Get(i); f.IsList() {
				got = append(got, string(f.Name()))
			}
		}
		if !slices.Equal(got, repeated) {
			t.Errorf("%s repeats %v, want %v", message, got, repeated)
		}
	}

	if request := smMessage(t, "CreateAdjustmentRequest"); request != nil {
		var choice []string
		if target := request.Oneofs().ByName("target"); target != nil {
			for i := range target.Fields().Len() {
				choice = append(choice, string(target.Fields().Get(i).Name()))
			}
		}
		if !slices.Equal(choice, []string{"corrects_batch_id", "item"}) {
			t.Errorf("the target of a correction is a choice of %v", choice)
		}
		if f := request.Fields().ByName("expected_balance"); f != nil && !f.HasOptionalKeyword() {
			t.Error("expected_balance has no presence, so 0 and a missing balance read the same")
		}
	}
	for _, message := range []string{"Adjustment", "CreateAdjustmentRequest", "CreateAdjustmentResponse"} {
		for _, field := range umFields(t, message) {
			if regexpTyped.MatchString(field) {
				t.Errorf("%s has the typed field %q", message, field)
			}
		}
	}

	service := paymentv1.File_platform_payment_v1_payment_proto.Services().ByName("PaymentService")
	for _, call := range sellerMoneyCalls {
		m := service.Methods().ByName(protoreflect.Name(call))
		if m == nil {
			t.Errorf("rpc %s is missing", call)
			continue
		}
		if string(m.Input().Name()) != call+"Request" || string(m.Output().Name()) != call+"Response" {
			t.Errorf("rpc %s takes %s and answers %s", call, m.Input().Name(), m.Output().Name())
		}
	}
}

func TestWhoMayCallIsDocumented(t *testing.T) {
	fd, _ := monFile(t)
	for call, keys := range map[string][]string{
		"CreateAdjustment": {
			"wallet.adjust", "PERMISSION_DENIED", "wallet of the caller", "only the named items are settled", "ORDER_ZERO is never",
			"ADJUSTMENT_OTHER_ITEM_OPEN", "ADJUSTMENT_BALANCE_CHANGED", "expected_balance",
		},
		"ListAdjustments":         {"wallet.adjust"},
		"ListReconciliationItems": {"wallet.adjust"},
		"ListSellerDebts":         {"wallet.view"},
		"GetOrderStatement": {
			"payment.view", "seller who has something of the order in the books", "one seller", "NOT_FOUND", "buyer", "other sellers", "staff only",
		},
	} {
		monHas(t, call, monComment(fd, monMethod(t, fd, call)), keys...)
	}
}

func TestTheEventsNameOneReaderAndNoBankDetail(t *testing.T) {
	smExact(t, "PayoutChanged", map[int]string{
		1: "string payout_id", 2: "string seller_id", 3: "int64 amount", 4: "PayoutStatus status", 5: "PayoutFailure failure",
		6: "PayoutRejectReason reject_reason", 7: "int32 version", 8: "Timestamp changed_at",
	})
	umShape(t, "SellerBalanceChange", umValues(t, "SellerBalanceChange", "SELLER_BALANCE_CHANGE_"),
		umNumbered("UNSPECIFIED", "ORDER_RELEASED", "DEBT_OPENED", "DEBT_CLOSED", "CORRECTED"))
	smExact(t, "SellerBalanceChanged", map[int]string{
		1: "string id", 2: "string seller_id", 3: "SellerBalanceChange change", 4: "int64 amount", 5: "string order_id",
		6: "SellerDebtCause debt_cause", 7: "AdjustmentReason adjustment_reason", 8: "Timestamp changed_at",
	})
	smExact(t, "UnmatchedMoneyChanged", map[int]string{
		1: "string id", 2: "string buyer_id", 3: "string order_id", 4: "int64 amount", 5: "UnmatchedMoneyReason reason",
		6: "UndoTransferState state", 7: "PaymentMethod payment_method", 8: "int32 version", 9: "Timestamp changed_at",
	})
	for message, want := range map[string][]string{
		"PayoutChanged":         {"payout_id", "seller_id"},
		"SellerBalanceChanged":  {"id", "seller_id", "order_id"},
		"UnmatchedMoneyChanged": {"id", "buyer_id", "order_id"},
	} {
		m := smMessage(t, message)
		if m == nil {
			continue
		}
		var got []string
		for i := range m.Fields().Len() {
			switch f := m.Fields().Get(i); f.Kind() {
			case protoreflect.StringKind, protoreflect.BytesKind:
				got = append(got, string(f.Name()))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s has the strings %v, want %v", message, got, want)
		}
	}
}
