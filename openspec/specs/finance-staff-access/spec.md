# finance-staff-access Specification

## Purpose
Who of the staff reads and decides on payments, payouts, provider refunds, wallets and xu.

## Requirements

### Requirement: Money is read and decided by permission

`payment` and `promotion` SHALL ask for a staff permission of a principal of type user: `ListPayouts` for `payout.view`, `ResolvePayout` for `payout.decide`, `ListProviderRefunds` for `refund.view`, `ResolveProviderRefund` for `refund.decide`, `GetXuLiability` for `xu.view`. In calls shared with buyers and sellers, `payment.view` SHALL open `GetPayment` and `GetPaymentAttempt` of anybody, `wallet.view` `GetSellerWallet`, `GetWalletBalance`, `ListLedgerEntries` and `GetOrderSettlement` of any seller, and `payout.view` `ListPayoutHistory` of any seller. In `order`, `payment.refund` SHALL open `CreateGoodwillRefund` of any order (`goodwill-refunds`), without `order.view`. The scopes `admin` and `promotion.admin` SHALL open none of them. A service with `payment:write` SHALL still resolve a payout and SHALL NOT release the money of a banned seller. `ProcessMockPayment` SHALL accept the buyer only. What a buyer or a seller may do with the own payment and wallet SHALL NOT change.

#### Scenario: Finance rights: Each permission opens its own calls
- **WHEN** a member holding exactly one of the eight permissions, a principal with only `admin` and `promotion.admin`, and a service with all eight names call each of the calls
- **THEN** the member gets the calls of that permission and is refused on all others, and the other two are refused on all
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestEachFinancePermissionOpensItsOwnCalls`; `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`; `contexts/growth/promotion/internal/rpc/xu_test.go` `TestXuLiabilityNeedsXuView`

#### Scenario: Finance rights: A view does not decide
- **WHEN** a member with `payout.view` only resolves a payout, and one with `refund.view` only resolves a refund
- **THEN** both are refused, nothing changes and no audit entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestAViewPermissionDecidesNothing`

#### Scenario: Finance rights: Every decision is audited
- **WHEN** a member with the permission resolves a payout and resolves a provider refund, first with the audit store down and then with it up
- **THEN** each call is `UNAVAILABLE` and changes nothing, and then writes exactly one audit entry with the member as actor before the change
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestEveryFinanceDecisionIsAuditedFirst`

#### Scenario: Finance rights: A member who also sells the order
- **WHEN** a person with `payment.refund` who is the seller of the order refunds it, and a seller without the permission refunds an own order
- **THEN** the first refund is audited and the second is not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAMemberWhoSellsIsAudited`, `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestASellerRefundNeedsNoAudit`

#### Scenario: Finance rights: The service path
- **WHEN** a service with `payment:write` resolves a payout, and resolves one of a banned seller with `release_banned`
- **THEN** the first succeeds and the second is refused
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestTheServiceStillResolvesAPayout`

#### Scenario: Finance rights: The history hides the account
- **WHEN** a member with `payout.view` and the seller read the payout history that holds a pending and a completed payout
- **THEN** the member sees the full account number only on the pending one, and the seller on both
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestThePayoutHistoryIsMaskedForStaff`

#### Scenario: Finance rights: The team works, another team cannot
- **WHEN** the owner makes a group with `payout.view` and `payout.decide` and one with `voucher.view`, and a member of each opens `/admin/payouts`
- **THEN** the first rejects a pending payout on the page, and the second is refused on the page and by the API
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/finance_team.feature` `Finance team: Rejects a payout`
