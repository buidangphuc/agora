## ADDED Requirements

### Requirement: Proceeds are held until the order can no longer be returned

The withdrawable amount SHALL be `max(0, balance - held)`. `balance` SHALL be the ledger sum. `held` SHALL be the sum over the `ORDER_SETTLEMENT` and `COD_PLATFORM_SHARE` credits of the seller whose order has no stored `OrderReturnsClosed`, each net of the deductions, commissions, reversals and clawbacks of its order and never below 0. `RequestPayout` SHALL refuse an amount above the withdrawable amount and write nothing, decided in the transaction and under the seller lock that write the payout. No setting SHALL shorten or switch off the hold. The release SHALL be stored by order id, also when no credit of the order exists yet, and a repeated event SHALL change nothing.

#### Scenario: Payout hold: An order on its way or in its window adds nothing
- **WHEN** a seller has one paid order, one shipped order and one completed order without `OrderReturnsClosed`, and asks for a payout of 1
- **THEN** it fails with `FAILED_PRECONDITION`, the ledger has no `PAYOUT` entry and the balance is the full sum
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestProceedsAreHeldUntilTheReturnsAreClosed`

#### Scenario: Payout hold: A closed order is payable
- **WHEN** `OrderReturnsClosed` arrives for one of two orders of 300000 and 500000
- **THEN** a payout of the first amount is accepted, and one more of 1 is refused as held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestOnlyTheClosedOrderIsPayable`

#### Scenario: Payout hold: The release comes before the credit
- **WHEN** `OrderReturnsClosed` of a cash order is handled before its `OrderCompleted`
- **THEN** the share of the platform is withdrawable as soon as it is credited
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestAReleaseBeforeTheCreditCounts`

#### Scenario: Payout hold: The event comes twice
- **WHEN** the same event is handled twice
- **THEN** one release is stored and the second succeeds
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestARepeatedReleaseChangesNothing`

#### Scenario: Payout hold: A held sale is held net
- **WHEN** a held sale has a commission and two partial refunds
- **THEN** exactly the rest is held, and older released money stays withdrawable
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAHeldSaleIsHeldNetOfItsDeductions`

#### Scenario: Payout hold: Payouts at the same time
- **WHEN** 8 payouts of 40000 run at the same time with 100000 withdrawable and 500000 held
- **THEN** exactly 2 succeed
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_ConcurrentPayoutsCannotOverdraw`

#### Scenario: Payout hold: From the sale to the payout
- **WHEN** a buyer pays an order of a new seller, the seller asks for a payout, the order is shipped, completed and its window ends
- **THEN** the first request is refused as held, and a request after the window is accepted
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/payout_hold.feature` `Payout hold: From the sale to the payout`

### Requirement: A payout refusal says why without amounts

An amount above the balance SHALL fail with `FAILED_PRECONDITION` and the message `insufficient wallet balance`. An amount within the balance and above the withdrawable amount SHALL fail with `FAILED_PRECONDITION`, reason `FUNDS_ON_HOLD` and the message `amount is held while its orders can be returned`. No message SHALL hold an amount or a date.

#### Scenario: Payout refusal: Too much and held
- **WHEN** a seller with 500000, all held, asks for 500001 and for 100000
- **THEN** the first is refused as insufficient, the second as held, and neither message holds a number
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

### Requirement: A fee after a payout request does not block the payout

A PENDING payout SHALL be completed only while `balance + fees >= held`, where `fees` are the plan fees booked after the payout was requested, as a positive amount. `can_complete` of the payout queue SHALL follow the same rule.

#### Scenario: Payout cover: A plan fee took held money
- **WHEN** a seller with 100000 free and 400000 held asks for 100000, and a plan fee of 199000 is charged
- **THEN** the payout can be completed and `can_complete` is true
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_cover_test.go` `TestAFeeAfterTheRequestDoesNotBlockThePayout`

#### Scenario: Payout cover: A refund still blocks
- **WHEN** the released sale behind a requested payout is refunded in full
- **THEN** completing is refused with `SELLER_BALANCE_SHORT` and `can_complete` is false
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_cover_test.go` `TestARefundAfterTheRequestBlocksThePayout`

### Requirement: The wallet shows what can be paid out

`GetWalletBalance` SHALL return the balance, the withdrawable amount and the held amount, the last never above the balance and never below 0. The wallet page of the seller app SHALL show the withdrawable amount as "Có thể rút" and the held one as "Đang giữ" with the reason, and the payout form SHALL check against the withdrawable amount. While the balance is negative the page SHALL also show the debt as "Đang nợ".

#### Scenario: Wallet: Free and held money
- **WHEN** a seller has 300000 released and 500000 held
- **THEN** the call returns 800000, 300000 and 500000, and the page shows the last two under their names
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_balance_test.go` `TestTheWalletSplitsFreeAndHeldMoney`; `apps/seller/src/app/seller/wallet/page.test.tsx` `shows what can be paid out and what is held`

#### Scenario: Wallet: Held money that a fee has used
- **WHEN** a seller has 500000 held and paid a fee of 199000
- **THEN** held is 301000 and withdrawable is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_balance_test.go` `TestHeldMoneyIsAtMostTheBalance`

#### Scenario: Wallet: A debt is shown
- **WHEN** a seller's balance is -199000
- **THEN** the page shows 199000 under "Đang nợ"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/page.test.tsx` `shows the debt of a negative balance`

#### Scenario: Wallet: More than is free
- **WHEN** a seller types an amount above the withdrawable one and below the balance
- **THEN** the form refuses it without a call
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `refuses an amount above what can be paid out`

## MODIFIED Requirements

### Requirement: A refund consumes the held amount it was held for

A refund of a sale that is still held SHALL reduce that sale's held amount rather than the seller's
withdrawable money; a refund of a released sale SHALL reduce the withdrawable amount.

#### Scenario: A refund of a held sale leaves older proceeds withdrawable

- **WHEN** a seller has a released 300000 sale and a held 500000 sale, and the held sale is refunded in full
- **THEN** a payout of 300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundOfHeldSaleLeavesOlderProceedsWithdrawable`

#### Scenario: A refund of a sale past the window reduces what can be paid out

- **WHEN** a seller's only credit is a released 500000 sale and 200000 of it is refunded
- **THEN** a payout of 300001 fails with `FAILED_PRECONDITION` `insufficient wallet balance` and a payout of
  300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundPastWindowReducesWithdrawable`

## REMOVED Requirements

### Requirement: Payouts draw only on proceeds outside the hold window

**Reason**: The hold ends with the returns of the order, not after a number of days from the payment.
**Migration**: Requirement "Proceeds are held until the order can no longer be returned".

### Requirement: Payout refusals say why without revealing amounts

**Reason**: No release date is known.
**Migration**: Requirement "A payout refusal says why without amounts".

### Requirement: The hold window is configured and validated at startup

**Reason**: There is no hold window any more.
**Migration**: Remove `PAYOUT_HOLD_DAYS` and `PAYOUT_HOLD_WINDOW` from every environment.
