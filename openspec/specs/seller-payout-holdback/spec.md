# seller-payout-holdback Specification

## Purpose
Defines how much of a seller's wallet may be withdrawn: sale proceeds stay in the platform until the refund window
has passed, so a refund of a fresh sale is always covered.

## Requirements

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

### Requirement: A bank payout request is one store transaction

`RequestPayout` SHALL take the per-seller lock, check the balance and the hold, insert the `payout_requests` row and write the batch `payout:<payout_id>`, which takes the amount from the wallet, in one database transaction. A failure at any step SHALL roll the whole transaction back: no batch and no payout request remain.

#### Scenario: A failed payout row insert leaves no debit and no compensating row
- **WHEN** the payout-request insert step of `RequestPayout` or the write of the batch fails
- **THEN** the call returns an error, the seller's ledger has 0 `PAYOUT` entries (no debit, no return) and `payout_requests` has 0 rows for the seller
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxRollsBackDebitWhenInsertFails` (Postgres integration)

#### Scenario: A successful request writes the debit and the row together
- **WHEN** a VERIFIED seller with 500000 withdrawable requests a bank payout of 200000
- **THEN** the ledger has exactly one PENDING `PAYOUT` entry of -200000, `payout_requests` has one PENDING row of 200000 whose id is the reference of the entry, and the balance is 300000
- **VERIFIED BY**: `payment` `internal/payment` `TestService_RequestPayout`

#### Scenario: A refused payout writes nothing
- **WHEN** the amount is above the balance, or above the withdrawable amount
- **THEN** the call fails with `FAILED_PRECONDITION` (`insufficient wallet balance` or the hold message), and the ledger and `payout_requests` are unchanged
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutRefusalWritesNothing`

#### Scenario: Concurrent payout requests cannot overdraw
- **WHEN** a seller with 100000 withdrawable sends eight concurrent `RequestPayout` calls of 40000, each with its own idempotency key
- **THEN** exactly two succeed, six fail with `FAILED_PRECONDITION`, and the ledger and `payout_requests` each hold exactly two payout rows
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxConcurrentRequestsCannotOverdraw` (Postgres integration)

### Requirement: A bank payout request is idempotent on its key

`RequestPayoutRequest.idempotency_key` SHALL be required (1 to 64 characters of `[A-Za-z0-9._:-]`); an empty or invalid key SHALL fail with `INVALID_ARGUMENT` before the verification gate, the ledger or the payout table is touched. The debit SHALL be keyed on the seller and the key inside the payout transaction, and `payout_requests` SHALL hold the key with a unique constraint per seller. A repeat of the same key and amount by the same seller SHALL return the first payout and debit nothing, even if the balance has since dropped or the repeat carries other bank details; the same key with another amount SHALL fail with `ALREADY_EXISTS` and write nothing. The same key from another seller SHALL create that seller's own payout.

#### Scenario: A repeated key debits once and returns the first payout
- **WHEN** a seller sends `RequestPayout` of 200000 with key "k-1" twice
- **THEN** both calls return the same payout id, the ledger has exactly one `PAYOUT` entry of -200000 and the balance is reduced once
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutRepeatedKeyDebitsOnce`

#### Scenario: Eight concurrent calls with one key debit once
- **WHEN** a seller sends eight concurrent `RequestPayout` calls with the same key
- **THEN** every call returns the same payout id and exactly one `PAYOUT` entry and one `payout_requests` row exist
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxConcurrentSameKeyDebitsOnce` (Postgres integration)

#### Scenario: A replay after the balance dropped still returns the first payout
- **WHEN** the seller repeats key "k-1" after the balance fell below the amount
- **THEN** the call returns the first payout with no refusal and writes nothing
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutReplayAfterBalanceDropReturnsFirst`

#### Scenario: A repeated key with another amount is refused
- **WHEN** a seller sends `RequestPayout` of 200000 with key "k-1", then 300000 with key "k-1"
- **THEN** the second call fails with `ALREADY_EXISTS`, exactly one payout and one `PAYOUT` entry of -200000 exist
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutSameKeyOtherAmountIsRefused`

#### Scenario: Different keys make different payouts
- **WHEN** a seller sends two `RequestPayout` calls of 100000 with keys "k-1" and "k-2"
- **THEN** two payouts and two debits exist
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutDifferentKeysDebitTwice`

#### Scenario: A missing or malformed key is rejected before anything is read
- **WHEN** a seller calls `RequestPayout` with an empty key, or a key of 65 characters, or a key containing a space
- **THEN** each call fails with `INVALID_ARGUMENT`, `GetVerificationStatus` is not called and the ledger and `payout_requests` are unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestRequestPayoutRejectsMissingOrMalformedKey`

#### Scenario: Another seller reusing a key gets its own payout and cannot read the first
- **WHEN** seller B calls `RequestPayout` with the key seller A already used
- **THEN** B receives a new payout owned by B, A's payout is unchanged, and a user who is not the `seller_id` still gets `PERMISSION_DENIED`
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutKeyIsScopedPerSeller`

### Requirement: A payout is approved only while the seller's money covers it

`ResolvePayout` with outcome APPROVED SHALL be refused with `FAILED_PRECONDITION` and `ErrorInfo` reason `SELLER_BALANCE_SHORT` when the seller's ledger balance, with the plan fees booked after the request added back, is below the money on hold. The held money is the `held` sum of the payout request rule at the time of the approval. The check SHALL run under the seller lock in the transaction of the approval, after the check for a repeat, and a refusal SHALL write nothing to the ledger or the payout row. REJECTED, COMPLETED and FAILED SHALL NOT be subject to this rule: a transfer that was made is recorded, whatever the balance is.

#### Scenario: Payout queue: A payout whose money was refunded can only be rejected
- **WHEN** a seller with a released credit of 100 requests a payout of 100, the sale is refunded in full, and a member with `payout.decide` approves the payout and then rejects it
- **THEN** the approval fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT` and the payout still reads PENDING, and the rejection succeeds and the balance is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/payout_balance_test.go` `TestResolvePayoutRefusesCompletedAfterTheMoneyWasRefunded`, `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestResolvePayoutShortBalanceCarriesItsReason`

#### Scenario: Payout queue: A new sale still on hold does not hide the debt
- **WHEN** the same seller also has a new sale of 200 inside the hold window and a member with `payout.decide` approves the payout
- **THEN** the call fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT`
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/payout_balance_test.go` `TestResolvePayoutHeldSaleDoesNotCoverTheDebt`

#### Scenario: Payout queue: Rejecting one payout makes the other one payable
- **WHEN** a seller with a released credit of 100 requests two payouts of 50, 50 of the sale is refunded, and a member with `payout.decide` rejects one payout
- **THEN** the approval of the other payout was refused before the rejection and succeeds after it
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/payout_balance_test.go` `TestResolvePayoutRejectingOneMakesTheOtherCompletable`

#### Scenario: Payout queue: Repeating a completed payout is never refused
- **WHEN** a payout is approved, the sale is refunded in full afterwards, and the payout is completed twice
- **THEN** both calls return the COMPLETED payout, the ledger does not change, and the seller is in debt
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/payout_balance_test.go` `TestResolvePayoutRepeatOfCompletedIsNotChecked`

### Requirement: Staff list payouts by status, by transfer code or as unclaimed

`PaymentService.ListPayouts` SHALL accept only a principal of type user holding `payout.view`; any other principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. The request SHALL name exactly one of a known payout status, a transfer code, and the unclaimed payouts, otherwise `INVALID_ARGUMENT`. Rows SHALL be ordered by request time and id, oldest first, 20 per page by default and at most 100. The cursor SHALL name the last row seen, so a payout that moves between two pages neither hides nor repeats another payout; a malformed cursor is `INVALID_ARGUMENT`. Each row, in every state and with every filter, SHALL carry the payout, the seller's ledger balance, `seller_banned` and `can_approve`, which is true exactly when the payout is PENDING, its account is not erased and an approval would pass the balance rule, and `money_short`, which is true exactly when the payout is in PROCESSING and its seller's money no longer passes that rule. The balances of a page SHALL come from one query for all its sellers. No page SHALL read the whole table. The full account number SHALL be returned to staff only for a payout in PENDING or PROCESSING, in the list, in the answer of `ResolvePayout` and in the history; for every other status the server SHALL return a mask that shows at most the last 4 characters.

#### Scenario: Payout queue: Pages stay stable while payouts are resolved
- **WHEN** 5 payouts are PENDING, two of them requested at the same instant, a member with `payout.view` reads a page of 2, the first payout is rejected, and the member reads the next pages
- **THEN** the pages list the 5 payouts once each, oldest first
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_queue_test.go` `TestListPayoutsByStatusPagesOldestFirst`

#### Scenario: Payout states: Payouts are found by code and as unclaimed
- **WHEN** two payouts of two sellers were paid, one of them was returned after its owner was erased, and staff search for the code of each, once in small letters and with spaces around it, and then for the unclaimed ones
- **THEN** each code finds its own payout in its state, the last list holds only the returned one, and an unknown code gives an empty list
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_queue_test.go` `TestPayoutsAreFoundByCodeAndAsUnclaimed`

#### Scenario: Payout states: The reads use their indexes
- **WHEN** 100000 payouts are stored and the plans of a page by status, by code and of the unclaimed, and of the nightly read are made without knowing the parameters
- **THEN** none of them scans the whole table
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_queue_test.go` `TestThePayoutReadsUseTheirIndexes`

#### Scenario: Payout queue: Each row says whether the payout can be completed
- **WHEN** seller A has a covered PENDING payout and one in PROCESSING, seller B one whose money was refunded and a new sale on hold, and the erased seller C a covered PENDING one
- **THEN** all rows carry their seller's ledger balance, and `can_approve` is true only for the first one of A
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_queue_test.go` `TestSellerFundsMatchesTheResolveRule`, `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestListPayoutsReturnsBalanceAndCanApprove`

#### Scenario: Payout states: An approved payout that is no longer covered is marked
- **WHEN** a seller has 300000 that are free and a sale of 100000 on hold, his payout of 300000 is approved, and a refund of 50000 of an older order is then booked; and in another case nothing is booked
- **THEN** the first row in PROCESSING has a balance of 50000, `money_short` true and is not below 0, the second has `money_short` false, and both can be completed
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestAnApprovedPayoutThatIsNoLongerCoveredIsMarked`

#### Scenario: Payout queue: Only an admin may list payouts
- **WHEN** a seller, a service principal with `payment:write` and a caller without a principal call `ListPayouts`
- **THEN** the first two get `PERMISSION_DENIED` and the last gets `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestListPayoutsNeedsAdmin`

#### Scenario: Payout queue: The account number is masked once a payout is resolved
- **WHEN** a payout with the account number "0123456789" is listed as PENDING, approved, listed as PROCESSING, completed, and listed as COMPLETED, and two others are rejected and returned by the bank
- **THEN** the PENDING and the PROCESSING row and the answer of the approval carry the full number, and the answers and rows of COMPLETED, REJECTED and FAILED carry "******6789"
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestListPayoutsMasksResolvedAccountNumbers`

#### Scenario: Payout queue: An invalid list request is rejected
- **WHEN** a member with `payout.view` calls `ListPayouts` without a filter, with a status and a code, with an unknown status, with a code that is too short, with one that has a sign that no code has, and with a malformed cursor
- **THEN** each call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestListPayoutsRejectsAnInvalidRequest`

### Requirement: Money of a banned seller stays until a person decides

`payment` SHALL store status and time of each `UserStatusChanged`, in the consumer group `payment.account-status` that starts at the beginning of `identity.events`, and an older event SHALL change nothing. The same group SHALL delete the row on `UserErased`. For a seller with status `banned`, `RequestPayout` SHALL fail with `FAILED_PRECONDITION`, reason `SELLER_BANNED`, except for a repeated idempotency key, which returns the first payout. `ResolvePayout` with APPROVED SHALL fail the same way unless `release_banned` is set; REJECTED, COMPLETED and FAILED SHALL work as for any other seller, because after the approval the money may have left. `release_banned` SHALL be accepted only with APPROVED (`INVALID_ARGUMENT`), and the audit entry SHALL hold it. Status and decision SHALL take the seller lock. `ListPayouts` SHALL carry `seller_banned`, also for a payout in PROCESSING; `can_approve` SHALL NOT speak of the ban.

#### Scenario: Banned money: A request before the ban
- **WHEN** a seller asks for a payout, is banned, and a member with `payout.decide` approves it without and then with the release
- **THEN** the first call is refused with `SELLER_BANNED`, the second moves it to PROCESSING and its audit entry holds `release_banned`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerNeedsARelease`

#### Scenario: Banned money: Rejecting works
- **WHEN** a member with `payout.decide` rejects the payout of a banned seller
- **THEN** the amount is back in the balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerCanBeRejected`

#### Scenario: Banned money: A ban after the approval
- **WHEN** the sellers of two payouts in PROCESSING are banned, and staff complete one and end the other with NOT_SENT, both without a release
- **THEN** the list showed both as banned, the first reads COMPLETED, and the money of the second is back in the balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestABanAfterTheApprovalStopsNothing`

#### Scenario: Banned money: A new request
- **WHEN** a banned seller asks for a payout, and repeats a key from before the ban
- **THEN** the first is refused with `SELLER_BANNED`, the second returns the first payout
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestABannedSellerCannotAskForAPayout`

#### Scenario: Banned money: A service cannot release
- **WHEN** a service with `payment:write`, also one that has the name `payout.decide`, approves with the release, and a member with `payout.decide` rejects and completes with it
- **THEN** the first gets `PERMISSION_DENIED`, the others `INVALID_ARGUMENT`, and nothing is audited
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestOnlyAPersonReleasesMoneyOfABannedSeller`

#### Scenario: Banned money: Old and late events
- **WHEN** a ban was sent before the first start of the group, an older `active` arrives later, and then the ban is lifted
- **THEN** the seller is banned until the last event
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_kafka_test.go` `TestABanBeforeTheFirstStartIsApplied`; `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestAnOlderStatusChangesNothing`

#### Scenario: Banned money: A ban at the moment of the decision
- **WHEN** 20 approvals and bans run at the same time
- **THEN** no payout is approved after the ban is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestABanAndADecisionDoNotOverlap`

#### Scenario: Banned money: Erasure
- **WHEN** the account of a banned seller is erased
- **THEN** no status row is left
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_test.go` `TestTheErasureDeletesTheStatus`

### Requirement: Proceeds are held until the order can no longer be returned

The withdrawable amount SHALL be `max(0, balance - held)`. `balance` SHALL be the ledger sum. `held` SHALL be, for each order without a stored `OrderReturnsClosed`, the sum of all entries of the seller for that order, never below 0 for one order, and then the sum over the orders, plus the open cash debts of the seller (`cash-debts`). It SHALL NOT depend on the kind of an entry, so a compensation is held like a sale, and the debt of one order SHALL NOT free the held money of another. Payouts and plan fees belong to no order and SHALL NOT count. `RequestPayout` SHALL refuse an amount above the withdrawable amount and write nothing, decided in the transaction and under the seller lock that write the payout. No setting SHALL shorten or switch off the hold. The release of an order SHALL NOT end a cash debt. The release SHALL be stored by order id, also when no credit of the order exists yet, and a repeated event SHALL change nothing.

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

#### Scenario: Payout hold: Any kind of entry of an open order is held

- **WHEN** a batch of every kind that belongs to an order is written for an order that is not released, and then `OrderReturnsClosed` of it arrives
- **THEN** the whole sum of the order is held before the event and withdrawable after it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAnyKindOfEntryOfAnOpenOrderIsHeld`

#### Scenario: Payout hold: The debt of one order frees nothing

- **WHEN** a seller has a held sale of 500000 and another order that stands at -5000
- **THEN** 500000 are held, the balance is 495000 and nothing can be withdrawn
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestTheDebtOfOneOrderFreesNothing`

#### Scenario: Payout hold: A release does not end a cash debt

- **WHEN** a seller has one order of 500000 and an open cash debt of 75290, and `OrderReturnsClosed` of the order arrives
- **THEN** 424710 can be withdrawn and 75290 stays held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAReleaseDoesNotEndACashDebt`

### Requirement: A payout refusal says why without amounts

An amount above the balance SHALL fail with `FAILED_PRECONDITION` and the message `insufficient wallet balance`. An amount within the balance and above the withdrawable amount SHALL fail with `FAILED_PRECONDITION`, reason `FUNDS_ON_HOLD` and the message `amount is held while its orders can be returned`. No message SHALL hold an amount or a date.

#### Scenario: Payout refusal: Too much and held
- **WHEN** a seller with 500000, all held, asks for 500001 and for 100000
- **THEN** the first is refused as insufficient, the second as held, and neither message holds a number
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

### Requirement: A fee after a payout request does not block the payout

A PENDING payout SHALL be approved only while `balance + fees >= held`, where `fees` are the plan fees booked after the payout was requested, as a positive amount. `can_approve` of the payout queue SHALL follow the same rule.

#### Scenario: Payout cover: A plan fee took held money
- **WHEN** a seller with 100000 free and 400000 held asks for 100000, and a plan fee of 199000 is charged
- **THEN** the payout can be approved and `can_approve` is true
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_cover_test.go` `TestAFeeAfterTheRequestDoesNotBlockThePayout`

#### Scenario: Payout cover: A refund still blocks
- **WHEN** the released sale behind a requested payout is refunded in full
- **THEN** the approval is refused with `SELLER_BALANCE_SHORT` and `can_approve` is false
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

### Requirement: Staff take a payout through its states

`PaymentService.ResolvePayout` SHALL accept only a principal of type user holding `payout.decide`; a seller, a buyer and every service, also one with `payment:write` or with the name `payout.decide`, SHALL get `PERMISSION_DENIED`, and no principal `UNAUTHENTICATED`. A member who is the seller of the payout SHALL get `PERMISSION_DENIED` for every outcome. An unknown payout SHALL be `NOT_FOUND`. All of these SHALL be decided before the audit write. No error text SHALL repeat an id, an amount, an account or a transfer code.

A payout SHALL move only from PENDING to PROCESSING (APPROVED) or REJECTED, from PROCESSING to COMPLETED or FAILED, and from COMPLETED to FAILED when the bank returned the money. The approval SHALL give the payout its transfer code, `AGR` and 12 random capital letters and digits, which no other payout has, which never changes, and which stays when the payout fails. COMPLETED SHALL need no further fact, FAILED a code of its reason, and REJECTED one. The code RETURNED_BY_BANK SHALL be accepted only for a COMPLETED payout and every other failure code only for one in PROCESSING. A fact that is missing, unknown or of another outcome SHALL be `INVALID_ARGUMENT` before the audit write. Typed text SHALL NOT be read or stored. Any other move SHALL be refused with `FAILED_PRECONDITION` and `ErrorInfo` reason `PAYOUT_STATE_CHANGED`, except for a transfer that is recorded too late: COMPLETED for a payout that FAILED with a code other than RETURNED_BY_BANK SHALL be refused with reason `PAYOUT_MONEY_IS_BACK`.

A repeat of the outcome that a payout already has SHALL succeed with `already_resolved` true, write nothing and keep the first facts, the transfer code included. The call that moves the payout SHALL answer `already_resolved` false.

REJECTED and FAILED SHALL give the full amount back exactly once, in the batch `payout:<payout_id>:back`: to the seller, or, when his account is erased, to ADJUSTMENT with the payout marked as unclaimed. They SHALL be refused with `FAILED_PRECONDITION` reason `PAYOUT_NOT_BOOKED` when the batch `payout:<payout_id>` does not exist. A return by the bank SHALL keep the transfer code and the time of the transfer.

Status, way back, debt and the event `PayoutChanged` SHALL be written in one transaction under the lock of the seller. An erased seller SHALL get no event. Each call that is not refused before SHALL run through the audit gate with the outcome and the code of the reason, never the transfer code, and the payout SHALL store the fingerprint of the person and never the raw id. `ListPayoutHistory` SHALL return the transfer code, the reasons and the times of approval, transfer and decision. The gateway routes the RPC for `payout.decide` (see `edge-route-policy`).

#### Scenario: Payout states: A payout that comes back gives the money back once
- **WHEN** a payout of 200000 is completed and then reported FAILED with RETURNED_BY_BANK twice, and a second completed payout is reported so by eight calls at the same time
- **THEN** each payout reads FAILED with its transfer code and time of transfer, has exactly one batch `payout:<payout_id>:back` of +200000 for the seller, and all calls but the first of each answer `already_resolved` true
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestAPayoutThatComesBackGivesTheMoneyBackOnce`

#### Scenario: Payout states: Every outcome in every status
- **WHEN** a payout in PENDING, PROCESSING, COMPLETED, REJECTED, FAILED with NOT_SENT and FAILED with RETURNED_BY_BANK gets APPROVED, REJECTED, COMPLETED, FAILED with NOT_SENT and FAILED with RETURNED_BY_BANK
- **THEN** five of the 30 calls move the payout, a repeat of the own outcome changes nothing, COMPLETED after NOT_SENT is `PAYOUT_MONEY_IS_BACK`, every other call is `PAYOUT_STATE_CHANGED`, and the Postgres store and the one in memory answer the same
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_test.go` `TestTheTableOfAPayout`

#### Scenario: Completing a payout moves the row and the ledger entry out of PENDING
- **WHEN** a member with `payout.decide` approves a PENDING payout of 200000 and then completes it
- **THEN** the payout reads PROCESSING and its `PAYOUT` line PENDING after the first call, both read COMPLETED after the second, the balance is unchanged and `GetPayoutObligations.pending_payouts` for the seller drops by 1 at the second
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutCompletedMovesRowAndLedgerEntry`

#### Scenario: Rejecting a payout returns the amount in the same transaction
- **WHEN** a member with `payout.decide` rejects a PENDING payout of 200000 with a code
- **THEN** the payout reads REJECTED, its `PAYOUT` line reads REJECTED, exactly one line of +200000 with status REJECTED and the payout as its reference exists, and the balance is back to its value before the request
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutRejectedReturnsAmountAtomically`

#### Scenario: A failure while returning the amount leaves the payout PENDING
- **WHEN** the write of the way back of a rejection fails
- **THEN** the call returns an error, and the payout and its ledger line still read PENDING
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutRolledBackWhenReversalFails`

#### Scenario: Resolving twice with the same outcome is a no-op
- **WHEN** the same payout is rejected twice, the second time with another code
- **THEN** the second call succeeds, the first code stays, exactly one way back exists and the balance was restored once
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutSameOutcomeTwiceIsNoop`

#### Scenario: Payout queue: A repeated resolve says that the payout was already resolved
- **WHEN** one member with `payout.decide` approves, completes or rejects a payout and a second member does the same with the same facts
- **THEN** the first answer has `already_resolved` false and the second has it true
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestResolvePayoutRepeatSaysAlreadyResolved`, `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutSameOutcomeTwiceIsNoop`

#### Scenario: Payout states: The approval makes the transfer code
- **WHEN** a payout is approved, approved again, completed and returned by the bank, 1000 others are approved, and one is rejected
- **THEN** the first has one code from its approval on that no later step changes, every code has the form of the contract and none occurs twice, and the rejected payout has none
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestTheApprovalMakesTheTransferCode`

#### Scenario: Payout states: A transfer for a payout that was recorded as not sent
- **WHEN** one member records NOT_SENT for an approved payout of 100000 and another member then completes it
- **THEN** the second call fails with `FAILED_PRECONDITION` reason `PAYOUT_MONEY_IS_BACK`, the payout stays FAILED with its code and without a time of transfer, the 100000 are in the wallet once, and the error text has neither the amount nor the code
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestATransferForAFailedPayoutSaysThatTheMoneyIsBack`

#### Scenario: Resolving with the other outcome is refused
- **WHEN** a COMPLETED payout is rejected, a REJECTED one is completed, and a PENDING one is completed without an approval
- **THEN** each call fails with `FAILED_PRECONDITION` reason `PAYOUT_STATE_CHANGED` and nothing changes
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutOtherOutcomeIsRefused`, `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestResolvePayoutOtherOutcomeCarriesItsReason`

#### Scenario: Concurrent opposite resolves leave exactly one outcome
- **WHEN** an approval and a rejection of one PENDING payout, and a completion and a failure of one in PROCESSING, run at the same time, 50 times each
- **THEN** in every run exactly one succeeds, the other fails with `FAILED_PRECONDITION`, and a way back exists exactly when the payout is REJECTED or FAILED
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutConcurrentOppositeOutcomes`

#### Scenario: An unknown payout is not found and an invalid outcome is rejected
- **WHEN** ResolvePayout is called for an unknown payout id, and in another call with outcome unspecified
- **THEN** the calls fail with `NOT_FOUND` and `INVALID_ARGUMENT`, no audit event is written, and no text has the id
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestResolvePayoutUnknownAndInvalid`

#### Scenario: Payout states: Each outcome needs its own facts
- **WHEN** FAILED and REJECTED come without a code and with an unknown one, and APPROVED and COMPLETED with a failure and with a reject reason
- **THEN** each call fails with `INVALID_ARGUMENT`, no audit event is written and the payout does not change
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestEachOutcomeNeedsItsFacts`

#### Scenario: Payout queue: A rejection without a reason is refused
- **WHEN** a member with `payout.decide` rejects a PENDING payout without a code, and in another call with typed text only
- **THEN** both calls fail with `INVALID_ARGUMENT`, no audit event is written and the payout still reads PENDING
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestResolvePayoutRejectedNeedsAReason`

#### Scenario: A seller cannot resolve their own payout
- **WHEN** the seller who owns a PENDING payout rejects it, and a service with `payment:write`, one with the name `payout.decide` and one with both try each outcome, with and without `release_banned`
- **THEN** all calls fail with `PERMISSION_DENIED`, no audit event is written and the payout still reads PENDING
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestResolvePayoutRefusesSellerAndUnscopedService`, `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestNoServiceResolvesAPayout`

#### Scenario: Payout states: Nobody decides the own payout
- **WHEN** a member with `payout.decide` who also sells approves and rejects his PENDING payout, completes one and reports NOT_SENT for one in PROCESSING, and reports RETURNED_BY_BANK for a COMPLETED one
- **THEN** each call fails with `PERMISSION_DENIED`, no audit event is written, no payout and no balance changes, and another member with `payout.decide` can approve the first one
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/finance_rights_test.go` `TestNobodyDecidesTheOwnPayout`

#### Scenario: An anonymous caller is refused
- **WHEN** a call without a principal reaches ResolvePayout
- **THEN** the call fails with `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestResolvePayoutAnonymousRefused`

#### Scenario: Rejecting a payout without a pending ledger entry is refused
- **WHEN** a PENDING payout whose batch `payout:<payout_id>` does not exist is rejected
- **THEN** the call fails with `FAILED_PRECONDITION`, no way back exists and the payout still reads PENDING
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_tx_test.go` `TestResolvePayoutRejectedWithoutPendingEntryIsRefused`

#### Scenario: A resolve is audited and records its resolver
- **WHEN** a member with `payout.decide` approves, completes and then reports the return of a payout
- **THEN** three audit events name the outcome, the last one the code of the reason, none holds the transfer code or an account, and the payout carries the fingerprint of the member as approver and resolver
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_resolve_test.go` `TestResolvePayoutIsAuditedWithResolver`

#### Scenario: Payout queue: The seller reads the outcome in the payout history
- **WHEN** one payout is rejected with WRONG_ACCOUNT, one is completed and one is returned by the bank, and the seller calls `ListPayoutHistory`
- **THEN** the first has its reason and no transfer code, the second its transfer code and time of transfer, the third both and the reason RETURNED_BY_BANK, each has a time of decision, and a PENDING payout has none of them
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestListPayoutHistoryShowsTheResolution`

#### Scenario: Payout states: Money of an erased owner goes to Agora
- **WHEN** a completed payout of 200000 is returned by the bank after its owner was erased, a PENDING payout of an erased owner is approved and then rejected, and the return is reported again
- **THEN** the approval fails with `FAILED_PRECONDITION` reason `PAYOUT_ACCOUNT_ERASED`, each way back has +200000 on ADJUSTMENT and no entry of a seller, both payouts are unclaimed, no event is written, and the repeat changes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestThePayoutOfAnErasedOwnerIsUnclaimed`

#### Scenario: Payout states: A way back closes a debt
- **WHEN** a seller is at -50000 with an open debt, because money of a sale went back after he asked for a payout of 200000, and the payout is rejected
- **THEN** his balance is 150000, his debt is closed, and the transaction writes one event of the payout and one of the closed debt
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestAWayBackClosesTheDebt`

#### Scenario: Payout states: A way back opens a debt that nobody noted
- **WHEN** a seller is at -150000 without an open debt, and his payout of 100000 is rejected
- **THEN** the rejection succeeds, his balance is -50000, one debt is open with a peak of 50000 and the newest batch that took money from him as its cause, and its opening is told once
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestAWayBackOpensADebtThatNobodyNoted`

#### Scenario: Payout states: Each step is told once
- **WHEN** a payout is approved, completed and returned by the bank, and each call comes twice
- **THEN** the outbox holds three events of the payout with the versions 2, 3 and 4, and none has the transfer code
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestEachStepOfAPayoutIsToldOnce`

#### Scenario: Payout states: No step without its event
- **WHEN** the write to the outbox fails while a payout is rejected
- **THEN** the call fails, the payout reads PENDING with version 1 and no way back exists
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_states_pg_test.go` `TestAPayoutDoesNotMoveWithoutItsEvent`

#### Scenario: Payout states: The database refuses a payout without its facts
- **WHEN** a payout of 0, one with an unknown status, one COMPLETED without a transfer code, one with a code of another form, two with one code, one COMPLETED without a time of transfer, one in PROCESSING without a time of approval, one PENDING with a transfer code, one FAILED without a code, one PENDING with a code and one PENDING that is unclaimed are stored directly
- **THEN** each write fails with a violation of its constraint
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestAPayoutRowHoldsItsFacts`

#### Scenario: Payout states: Payouts from before keep their facts
- **WHEN** the migration runs on a PENDING, a COMPLETED and a REJECTED payout and on one whose bank details were erased
- **THEN** status and amount of each are unchanged, the COMPLETED one has a transfer code and the times of approval and transfer, the REJECTED one the code OTHER, and the last one empty bank details and a row in `erased_accounts`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestThePayoutsOfBeforeKeepTheirFacts`

### Requirement: The night compares a payout with both of its batches

The nightly rule `payout_entry` SHALL compare every payout that changed in the period, and every one with an open item, with its batches. It SHALL name a payout without the batch of its amount, a COMPLETED one without a transfer code, a REJECTED or FAILED one without the way back that `unclaimed` says, and any other one with a way back. The texts of an item SHALL name only the parts that are wrong, and neither the status of the payout nor the seller, so that they stay equal while the payout moves.

#### Scenario: Payout states: A wrong way back is found
- **WHEN** a FAILED payout has no way back, one in PROCESSING has one, an unclaimed one came back to the seller, one that is not unclaimed came back to ADJUSTMENT, a COMPLETED one has no transfer code, and one of each status is right
- **THEN** `payout_entry` names the first five and none of the others, and no text holds the id of the seller
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/payout_test.go` `TestAWrongWayBackIsFound`

#### Scenario: Payout states: The text of a wrong payout stays while it moves
- **WHEN** a payout of 200000 in PROCESSING has a batch of 180000, is completed, and then reads FAILED with a missing way back
- **THEN** `payout_entry` gives the same two texts before and after the completion, and other texts, which name the way back too, after the last step
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/payout_test.go` `TestTheTextOfAWrongPayoutStaysWhileItMoves`

#### Scenario: Payout states: A payout that comes back later is compared again
- **WHEN** a payout was requested and paid 30 days ago, the bank returns it today, and its way back is missing
- **THEN** the comparison of today names it
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/payout_test.go` `TestAPayoutThatComesBackLaterIsComparedAgain`
