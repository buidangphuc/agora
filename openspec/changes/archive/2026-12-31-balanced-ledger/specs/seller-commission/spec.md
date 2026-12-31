## MODIFIED Requirements

### Requirement: A seller reads gross, commission and net of a settled order

`PaymentService.GetOrderSettlement` SHALL return, for an order whose sale is in the ledger: `credited`, `commission` (positive VND, 0 when none), `commission_reversed`, `refund_deducted`, `platform_voucher_clawback` and `xu_clawback` (each a positive sum over the undos of the order, 0 when none), `compensation` (what Agora paid the seller back for undos that it bears, less what it took back), `commission_rate_bps` (the rate kept with the sale) and `net = credited - commission + commission_reversed - refund_deducted - platform_voucher_clawback - xu_clawback + compensation`. The net SHALL be the sum of the entries of the seller for the order. It SHALL be callable by the seller the credit belongs to and by a user with `wallet.view`. It SHALL return
`NOT_FOUND` for any other caller, for an unknown order, and for an order that is not settled (unpaid, cancelled before
payment, or paid but not yet credited). An empty `order_id` SHALL return `INVALID_ARGUMENT`. `gateway` SHALL
forward it with the caller's credentials and reject an unauthenticated call with `UNAUTHENTICATED`. The call SHALL
write nothing.

#### Scenario: The seller reads the breakdown of a settled order

- **WHEN** the seller of the order of 310000 with a 14000 commission and no refunds calls `GetOrderSettlement` through
  the gateway
- **THEN** the response is credited 310000, commission 14000, commission_reversed 0, refund_deducted 0, net 296000,
  commission_rate_bps 500
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_SellerReadsTheBreakdownOfASettledOrder`

#### Scenario: The breakdown reflects a partial refund

- **WHEN** the same order has been refunded 124000 and the seller calls it again
- **THEN** commission_reversed is 5600, refund_deducted is 124000 and net is 177600
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_BreakdownReflectsAPartialRefund`

#### Scenario: An order settled without commission reports zero commission

- **WHEN** the seller calls it for an order of 320000 that was settled at a rate of 0 bps
- **THEN** credited is 320000, commission 0, commission_rate_bps 0 and net 320000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_OrderSettledWithoutCommissionReportsZeroCommission`

#### Scenario: Another seller gets NOT_FOUND

- **WHEN** a different seller calls it for that order
- **THEN** the call fails with `NOT_FOUND`, the same as for an unknown order id
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound`

#### Scenario: A buyer gets NOT_FOUND

- **WHEN** the buyer of the order calls it
- **THEN** the call fails with `NOT_FOUND`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound`

#### Scenario: An admin can read any settlement

- **WHEN** a member with `wallet.view` calls it for that order
- **THEN** the response equals the seller's
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AdminCanReadAnySettlement`

#### Scenario: An unsettled order is not found

- **WHEN** the seller calls it for an order that is `Pending`, and for one whose payment was voided by cancellation
- **THEN** each call fails with `NOT_FOUND`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_UnsettledOrderIsNotFound`

#### Scenario: A missing order id is rejected

- **WHEN** the seller calls it with an empty `order_id`
- **THEN** the call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_MissingOrderIDIsRejected`

#### Scenario: An unauthenticated call is refused

- **WHEN** the gateway receives the call without a token
- **THEN** it responds `UNAUTHENTICATED` and `payment` receives no request
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_settlement_test.go` `TestGetOrderSettlementUnauthenticatedIsRefused`

#### Scenario: Reading the settlement writes nothing

- **WHEN** the seller calls it ten times in a row
- **THEN** the ledger entry count and the balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_ReadingTheSettlementWritesNothing`

#### Scenario: The net of a fully refunded voucher order is zero
- **WHEN** an order paid 320000 with a platform voucher of 10000 (credited 330000) is refunded in full and the seller calls it
- **THEN** net is 0, `refund_deducted` is 320000 and `platform_voucher_clawback` is 10000
- **VERIFIED BY**: `payment` `internal/rpc` `TestGetOrderSettlement_NetIncludesPlatformVoucherClawback`

#### Scenario: An order without a platform voucher reports zero clawback
- **WHEN** the seller calls it for an order paid with no platform voucher and refunded in part
- **THEN** `platform_voucher_clawback` is 0
- **VERIFIED BY**: `payment` `internal/rpc` `TestGetOrderSettlement_NoVoucherReportsZeroClawback`

#### Scenario: A compensation counts in the net

- **WHEN** the seller of the worked order reads it after a goodwill refund of 20000 that Agora bears
- **THEN** `refund_deducted` is 18276, `xu_clawback` 1724, `platform_voucher_clawback` 2518, `commission_reversed` 1125, `compensation` 21393 and `net` 456650
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestTheSettlementNamesTheCompensation`

## REMOVED Requirements

### Requirement: The ledger store keeps commission rows unique and sign-consistent

**Reason**: the rows with a type and a sign of their own are gone. A batch of the balanced ledger has one entry for each account and sums to 0, which the database keeps.

**Migration**: `balanced-ledger`, requirements "Every batch of the ledger sums to zero" and "A batch is written once under a natural key". The old rows are not copied; the data of `payment` is reset with the release.
