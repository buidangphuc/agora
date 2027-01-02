# seller-money-journeys Specification

## Purpose
What staff and sellers do from end to end on the pages of the seller's money: a payout that is approved and then paid or comes back, a correction that opens a debt and a write-off that closes it, and the statement of a cash order.

## Requirements

### Requirement: Staff pay a seller out in two steps and can record that the money came back

On `/admin/payouts` a member with `payout.decide` SHALL approve a payout, and then confirm its transfer with the transfer code that the system made, or reject it with one of the given reasons. Until the transfer is confirmed, neither the page nor a notice SHALL say that the money was transferred. When the bank returns a paid payout, a member SHALL record it, and the wallet of the seller SHALL get the amount back exactly once, however often it is recorded. The release of a payout of a banned seller SHALL be asked at the approval. Each decision SHALL leave one audit entry without a transfer code or an account number.

#### Scenario: Seller money journeys: A payout is approved and paid, another is rejected

- **WHEN** a seller requests 100000 and 150000, and an admin approves the first, confirms its transfer, and rejects the second for wrong bank details
- **THEN** the first reads PROCESSING and then COMPLETED, the second is rejected, the balance falls by 100000 only, and the seller reads the transfer code and the reason in the payout history
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`

#### Scenario: Seller money journeys: The bank returns a paid payout

- **WHEN** an admin records that the bank returned a payout of 100000 that was COMPLETED, and the same call is sent again
- **THEN** the wallet has one line of -100000 and one of 100000, both FAILED, the balance is the one from before the request, the second call answers that it was done, and the seller is told once that the money is back
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The bank returns a payout that was paid`

#### Scenario: Seller money journeys: A transfer recorded too late keeps its dialog

- **WHEN** an admin has opened the transfer of an approved payout of 120000, a colleague records that it was not sent, and the admin confirms the transfer
- **THEN** the dialog stays open with the transfer code and says that the money is back, the payout is FAILED, and the balance is the one from before the request
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`

#### Scenario: Seller money journeys: A banned seller is released at the approval

- **WHEN** a seller is banned after the request, and an admin approves the payout with the release and records the transfer
- **THEN** the payout is COMPLETED, and the audit entry of the approval holds `release_banned` and the entry of the transfer does not
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The money of a banned seller`

#### Scenario: Seller money journeys: Another team cannot decide

- **WHEN** a member of the voucher team opens the page and calls `ListPayouts` and `ResolvePayout` with the outcome APPROVED
- **THEN** the page says "Không có quyền", and both calls answer HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/finance_team.feature` `Finance team: Rejects a payout`, `e2e/tests/e2e/features/admin/staff_groups.feature` `Voucher team: Everything else is refused`

### Requirement: Staff correct a wallet and end a debt on the pages

A member with `wallet.view` and `wallet.adjust` SHALL correct a line of a wallet from the page of that wallet, and SHALL write off a debt from the list of debts. The seller SHALL read the debt with its cause while it is open, and SHALL be told once that it opened and once that it ended. Both forms SHALL open with the amount filled in, show the balance that they send, and ask for no note and no bank reference. The audit log SHALL name the member for both.

#### Scenario: Seller money journeys: A correction opens a debt and a write-off closes it

- **WHEN** a member opens the correction of a sale of 475000, changes the amount to 495000 and confirms, and then writes off the debt of 20000 as it is filled in
- **THEN** the seller reads a debt of 20000 with the cause CORRECTION and the order, then no debt and a balance of 0, and has one notice of each, and no third notice about the correction
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/wallet_corrections.feature` `Wallet corrections: A correction opens a debt and a write-off closes it`

#### Scenario: Seller money journeys: A member who only reads wallets corrects nothing

- **WHEN** a member with `wallet.view` and without `wallet.adjust` calls `CreateAdjustment` for the same sale
- **THEN** the call fails with HTTP 403, and the balance stays as it was
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/wallet_corrections.feature` `Wallet corrections: A correction opens a debt and a write-off closes it`

### Requirement: The statement of an order is read on the pages, for a cash order too

The seller SHALL read the statement on the page of the order, and a member with `payment.view` by the id of the order on `/admin/payments`, also when the order has no payment. A cash order SHALL name the cash that the seller received and SHALL NOT count it in the net. The buyer of the order SHALL get NOT_FOUND.

#### Scenario: Seller money journeys: A cash order says what the seller has in hand

- **WHEN** a cash order of 500000 without xu and voucher is completed, and its seller, a member with `payment.view` and its buyer ask for the statement
- **THEN** the seller and the member read 500000 in cash, no entry and a net of 0, and the buyer gets HTTP 404
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/order_statement.feature` `Order statement: A cash order says what the seller has in hand`

#### Scenario: Seller money journeys: The statement adds up to the wallet

- **WHEN** 112000 of a credited order with a commission of 14000 is refunded, and the seller reads its statement
- **THEN** the totals are `COMMISSION` -14000, `COMMISSION_REVERSAL` 5600 and `REFUND_DEDUCTION` -112000 at 500 bps, and `net` is what the balance grew by
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/psc_commission.feature` `A 40% partial refund returns 40% of the commission`
