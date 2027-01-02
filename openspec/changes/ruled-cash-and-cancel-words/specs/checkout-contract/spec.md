## ADDED Requirements

### Requirement: A voucher quote names the minimum spend it refused

`platform.order.v1.VoucherQuote` SHALL gain `int64 min_spend = 8`, and `order` SHALL copy it from `promotion` for a voucher refused with `VOUCHER_REFUSAL_BELOW_MIN_SPEND`.

#### Scenario: A quote below the minimum of a voucher
- **WHEN** a checkout preview names a shop voucher and a platform voucher whose minimum spend the selection does not reach
- **THEN** each voucher quote carries its own `min_spend`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutPassesTheMinimumSpendOn`
