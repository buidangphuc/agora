## Context

`P` = `contexts/payment/payment/internal`, lines at `c4e763052`. L3 does not touch `payment.proto`, `P` or the refund pages.
Shared lists where L3 has other lines: `contracts/testdata/refusal-reasons.json` (rows of `order`), `apps/buyer/src/features/order/refusals.ts` (table `BUYER_REFUSALS`; this change edits `PAYMENT_REFUSALS`), `packages/web/contract/src/views/labels/**` and `labels.test.ts` (this change adds one set), `contracts/FEATURES.yaml`, `apps/{buyer,seller,admin}/FEATURES.yaml`. Whoever merges second keeps both.

## `payment.proto`

```proto
// Why the last try to send a refund failed.
enum ProviderRefundError {
  PROVIDER_REFUND_ERROR_UNSPECIFIED = 0; // no try failed
  PROVIDER_REFUND_ERROR_NO_ANSWER = 1;
  PROVIDER_REFUND_ERROR_NO_PROVIDER = 2; // the provider of the payment is not configured any more
  PROVIDER_REFUND_ERROR_REFUSED = 3;     // the provider said no; its code is in the log of payment
}
message ProviderRefund {              // existing
  ProviderRefundError last_error = 14;
}
message ListProviderRefundsRequest {  // existing
  string order_id = 4;                // only the transfers of this order
}
```

`ProviderRefund.last_error_code = 9`, `PaymentRefund.reason = 6` and `ProcessMockPaymentResponse.message = 3` get `[deprecated = true]`. `payment` stops filling the first and the third in this change, because no app needs them then.

## Refusals (finding 6)

| Reason | Today | gRPC code | Audience | Text |
|---|---|---|---|---|
| `PAYMENT_DEADLINE_PASSED` | `ErrPaymentDeadline` | FAILED_PRECONDITION | buyer | Đơn đã hết hạn thanh toán. |
| `ORDER_NOT_AWAITING_PAYMENT` | `ErrInvalidOrderState`, `ErrOrderNotAwaitingPayment`, `ErrPaymentCancelled`, `ErrPaymentRefunded` | FAILED_PRECONDITION | buyer | Đơn này không còn chờ thanh toán. |
| `CHECKOUT_MIXED` | `ErrMixedCheckout` | FAILED_PRECONDITION | buyer | Các đơn này không thể thanh toán cùng nhau. |
| `MOCK_PAYMENTS_DISABLED` | `errMockDisabled` and two bare status errors | FAILED_PRECONDITION | none | - |
| `PAYMENT_PROVIDER_MISSING` | `errNoProvider` | FAILED_PRECONDITION | none | - |
| `BANK_NOT_SUPPORTED` | `ErrUnknownBank`, two places | INVALID_ARGUMENT | seller | Ngân hàng này chưa được hỗ trợ. |
| `PAYOUT_KEY_TAKEN` | `ErrPayoutKeyConflict` | ALREADY_EXISTS | seller | Yêu cầu này đã được gửi với số tiền khác. Hãy tải lại trang và kiểm tra lịch sử rút tiền. |
| `PAYOUT_NOT_BOOKED` | `ErrPayoutEntryMissing` | FAILED_PRECONDITION | admin | Yêu cầu rút tiền này chưa được ghi sổ. Hãy báo kỹ thuật. |
| `FEE_REFERENCE_TAKEN` | `ErrFeeReferenceConflict` | ALREADY_EXISTS | none | - |

- One buyer reason for four causes: the person can only go back to the order, which says what happened. Two reasons for one situation would need two texts that say the same.
- All refusals of the table go through `grpcx.Rule` with `Reason` and `Domain`; the `if` chain in `Handler.fail` (`P/rpc/payment.go:90-114`) becomes rows of the same table, so there is one place. The bare `status.Error` calls become sentinel errors.
- The rule that a test holds: every rule of `payment` with FAILED_PRECONDITION or ALREADY_EXISTS has a reason. `contracts/refusal_reasons_contract_test.go` compares the table with the source in both directions, and the app tests ask each audience for its text.
- Values that the forms check themselves (note, bank reference, reason of a payout) stay without a reason.
- Readers: `PAYMENT_REFUSALS` in the buyer app; `payoutFailure` in the seller app reads the reason before the code, so `ALREADY_EXISTS` and `INVALID_ARGUMENT` get their text; the payout queue in the admin app.

## The error of a transfer (finding 8)

`refundError(code string) paymentv1.ProviderRefundError`: `NO_ANSWER` and `NO_PROVIDER` are the own words of `payment` (`P/payment/provider_refund.go:25-27`); empty is UNSPECIFIED; everything else came from the provider and is REFUSED. The column keeps the raw code, and the log line that says that a person must decide keeps it too, with the refund id.
Label set `providerRefundError`: NO_ANSWER "cổng thanh toán không trả lời", NO_PROVIDER "cổng thanh toán không còn được cấu hình", REFUSED "cổng thanh toán từ chối", UNSPECIFIED "chưa rõ lý do". The page writes "3 lần thử, cổng thanh toán từ chối".

## Transfers of an order

The SQL of `ListProviderRefunds` gets `AND ($n = '' OR p.id IN (...))` over the `transfer_id` of the undos of the order and the transfers of unmatched money whose transaction belongs to it. A transfer has the id of its undo or, for late money, its own, and `payment_undos.transfer_id` names both. Money that fits no order has no undo and stays under the filter "Tiền không khớp đơn". The page takes `?order=<id>`, shows it as a filter that can be removed, and then reads all states.

## Sentences (findings 5 and 7)

- `ProcessMockPayment` returns transaction and `success`. The three sentences in `P/payment/payment.go:185,192,215` go with the return value.
- `PaymentRefund.reason` repeats `source` since M4 (`P/store/refund.go:41-48`). The payment page of staff takes its words from `source`: ORDER_CANCEL "Hủy đơn", RETURN "Trả hàng", SELLER_OR_ADMIN "Hoàn tiền thiện chí". The map of words in `apps/admin/src/lib/gateway/payments.ts:76-80` goes.

## The word of the payment status

`payment` sets PARTIALLY_REFUNDED and REFUNDED when it books, before the transfer. So:

| Status | Today | Now |
|---|---|---|
| PARTIALLY_REFUNDED | Đã hoàn một phần | Đã chấp nhận hoàn một phần |
| REFUNDED | Đã hoàn tiền | Đã chấp nhận hoàn toàn bộ |

They stay true when the money arrived. Where it is, the stage says. The payment page of staff renames "Đã hoàn" and "Đã hoàn bằng xu" to "Đã ghi hoàn" and "Đã ghi hoàn bằng xu". "Đã hoàn" of a transfer that SUCCEEDED stays on the refund page: there the provider confirmed it.

## Decisions

- No values per provider in the enum before a real provider exists.
- `last_error` and not a changed `last_error_code`: the type of a field cannot change.
