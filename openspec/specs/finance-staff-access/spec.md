# finance-staff-access Specification

## Purpose
Who of the staff reads and decides on payments, payouts, provider refunds, wallets and xu.

## Requirements

### Requirement: Money is read and decided by permission

`payment` and `promotion` SHALL ask for a staff permission of a principal of type user: `ListPayouts` for `payout.view`, `ResolvePayout` for `payout.decide`, `ListProviderRefunds` for `refund.view`, `ResolveProviderRefund` for `refund.decide`, `CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` for `wallet.adjust`, `ListSellerDebts` for `wallet.view`, `GetXuLiability` for `xu.view`. In calls shared with buyers and sellers, `payment.view` SHALL open `GetPayment` and `GetPaymentAttempt` of anybody and `GetOrderStatement` of any order, `wallet.view` `GetSellerWallet`, `GetWalletBalance` with the debt, and `ListLedgerEntries` of any seller, and `payout.view` `ListPayoutHistory` of any seller. In `order`, `payment.refund` SHALL open `CreateGoodwillRefund` of any order (`goodwill-refunds`), without `order.view`. The scopes `admin` and `promotion.admin` SHALL open none of them. No service SHALL resolve a payout or correct a wallet, whatever its scopes. Nobody SHALL resolve the own payout, whatever the outcome, or correct the own wallet, whatever permission the person holds: the call SHALL be `PERMISSION_DENIED` before the audit. `GetOrderStatement` SHALL answer NOT_FOUND to everybody who does not hold `payment.view` and has nothing of the order as a seller in the books of `payment`, the buyer included. Staff SHALL see the full account number of a payout in PENDING and PROCESSING only. `ProcessMockPayment` SHALL accept the buyer only. What a buyer or a seller may do with the own payment and wallet SHALL NOT change.

#### Scenario: Finance rights: Each permission opens its own calls
- **WHEN** a member holding exactly one of the nine permissions, a principal with only `admin` and `promotion.admin`, and a service with all nine names call each of the calls
- **THEN** the member gets the calls of that permission and is refused on all others, and the other two are refused on all
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestEachFinancePermissionOpensItsOwnCalls`; `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestOnlyWalletAdjustOpensCorrections`; `contexts/payment/payment/internal/rpc/debts_test.go` `TestDebtsNeedWalletView`; `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestWhoReadsAStatement`; `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`; `contexts/growth/promotion/internal/rpc/xu_test.go` `TestXuLiabilityNeedsXuView`

#### Scenario: Finance rights: A view does not decide
- **WHEN** a member with `payout.view` only resolves a payout, one with `refund.view` only resolves a refund, and one with `wallet.view` only corrects a wallet
- **THEN** all three are refused, nothing changes and no audit entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestAViewPermissionDecidesNothing`; `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestOnlyWalletAdjustOpensCorrections`

#### Scenario: Finance rights: Every decision is audited
- **WHEN** a member with the permission resolves a payout, resolves a provider refund and corrects a wallet, first with the audit store down and then with it up
- **THEN** each call is `UNAVAILABLE` and changes nothing, and then writes exactly one audit entry with the member as actor before the change
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestEveryFinanceDecisionIsAuditedFirst`; `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestACorrectionIsAuditedFirst`

#### Scenario: Finance rights: A member who also sells the order
- **WHEN** a person with `payment.refund` who is the seller of the order refunds it, and a seller without the permission refunds an own order
- **THEN** the first refund is audited and the second is not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestAMemberWhoSellsIsAudited`, `contexts/ordering/order/internal/rpc/goodwill_audit_test.go` `TestASellerRefundNeedsNoAudit`

#### Scenario: Finance rights: The service path
- **WHEN** a service with `payment:write`, and one that also has the names `payout.decide` and `wallet.adjust`, try each outcome of a payout, the approval also with `release_banned`, and a correction
- **THEN** every call is `PERMISSION_DENIED`, nothing changes and no audit entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestNoServiceResolvesAPayout`; `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestOnlyWalletAdjustOpensCorrections`

#### Scenario: Finance rights: The history hides the account
- **WHEN** a member with `payout.view` and the seller read the payout history that holds a pending, an approved, a completed, a failed and a rejected payout
- **THEN** the member sees the full account number on the first two only, and the seller on all five
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestThePayoutHistoryIsMaskedForStaff`

#### Scenario: Finance rights: The team works, another team cannot
- **WHEN** the owner makes a group with `payout.view` and `payout.decide` and one with `voucher.view`, and a member of each opens `/admin/payouts`
- **THEN** the first rejects a pending payout on the page, and the second is refused on the page and by the API
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/finance_team.feature` `Finance team: Rejects a payout`

#### Scenario: Finance rights: Nobody decides about the own payout
- **WHEN** a member with `payout.decide` who also sells approves and rejects the own pending payout, completes and fails the own approved one, and records a return by the bank for the own completed one, and then approves the payout of another seller
- **THEN** each of the first five is `PERMISSION_DENIED` without an audit entry, a change of the payout or a booking, and the last is approved with one audit entry
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestNobodyDecidesTheOwnPayout`

#### Scenario: Finance rights: Nobody corrects the own wallet
- **WHEN** a member with `wallet.adjust` who also sells corrects the own wallet, and then the wallet of another seller
- **THEN** the first is `PERMISSION_DENIED` without an audit entry and without a booking, and the second is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestNobodyCorrectsTheOwnWallet`
