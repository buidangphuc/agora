## Context

`P` = `contexts/payment/payment/internal`. Read at `63a3d75f5` on 2027-01-01. Messages, tables, the rule of a debt, codes, texts and rights are in the design of `seller-money-contract`, which binds this one. Here is how `payment` does it.

What the code does today:

- Seven places write a batch with an entry of a seller, all under `lockSeller`. Four go through `pgUndoTx.Write` (`P/store/undo.go:66`), the others call `books.Write` in `RequestPayoutTx`, `returnPayout` and `ChargeFee`.
- `ReleaseOrder` inserts and does not look whether it did (`P/store/released_order.go:11`).
- A check returns differences. The job keeps the first one per rule and subject (`unique` in `packages/go/pkg/reconcile/reconcile.go`) and closes an item that a run no longer returns.
- `compareUndoBatches` can report one undo twice and walks a map (`P/reconcile/money.go`, `range v.batches`), so the text that is kept can change from night to night. A settled item needs a text that stays.
- `batchText` names the seller.
- `compareZero` adds up all batches of an order, so a correction with an order breaks it.
- Booking an undo reads the batches of an order by the undo in their reference (`sellerNet`, `takeBack` in `P/store/undo_ledger.go`). A correction has its own id there, so it changes no undo and no answer to `order`.

## Files

| File | What | Also changed by |
|---|---|---|
| `store/adjustment.go`, `store/fake/adjustment.go` (new) | `CorrectionStore`, `PostgresCorrections`, the twin | nobody |
| `store/debts.go`, `store/fake/debts.go` (new) | open debts | nobody |
| `store/reconcile_wallet.go` (new) | the reads of the three rules and of the settled texts, and `reconciliation_amounts` | nobody |
| `store/reconciliation_items.go`, `store/fake/reconciliation_items.go`, `rpc/reconciliation_items.go` (new) | the open items with their amounts | nobody |
| `store/{undo,released_order}.go`, `store/fake/{undo,released_order}.go` | debt at the end; the released order. The in-memory release keeps seller and time as change 1 stores them in `store/fake/books.go`, and the first release wins | nobody |
| `payment/adjustment.go` (new), `payment/service.go`, `payment/wallet_ledger.go` | checks, cursors, the option `WithCorrections`, the debt of a balance | nobody |
| `rpc/{adjustment,adjustment_errors,debts}.go` (new) | the three calls, refusals | nobody |
| `rpcerr/rpcerr.go` | the eight `ADJUSTMENT_*` in a `const` block of their own at the end of the file | `payout-states`: the `PAYOUT_*` lines of the present block |
| `contracts/testdata/refusal-reasons.json` | the rows `ADJUSTMENT_*` | `payout-states`: `PAYOUT_*` |
| `rpc/{refusal_reasons,error_table}_test.go` | one case for each `ADJUSTMENT_*` | `payout-states`: its own cases |
| `reconcile/money_test.go` | all but the helper `payout` | `payout-states`: the helper `payout` only. M7. Take all |
| `rpc/wallet_ledger.go` | field 20 of the balance | M7: field 4. Take both |
| `reconcile/money.go` | rules | M7. Take both |
| `app/app.go` | `payment.WithCorrections(store.NewPostgresCorrections(pool, money))` | M7. Take both |
| `docs/runbooks/alerts.md` | one paragraph | M7. Take both |

The requirement "The money of an order is compared undo by undo" is replaced by M7 `cash-debts` too. Who merges or archives second copies the block from `main` again and adds only its own rows, sentences and scenarios.

Only called, never edited: `AfterEntries`, `OpenDebtRow`, `TellBalance`, `AccountErased`, `save` of the in-memory `memoryMoney`, `books.CorrectionBatch`, `books.Write`, `lockSeller`, `queryFunds`, `batchesWhere`, `atOneMoment`.

## Types

```go
// store/adjustment.go
type ReconciliationSubject struct { Rule, ID string }
type AdjustmentAsked struct {
	Key, SellerID   string
	Amount          int64
	Reason          paymentv1.AdjustmentReason
	CorrectsBatchID string                // one of these two for WRONG_BOOKING
	Item            ReconciliationSubject
	AlsoSettles     []ReconciliationSubject
	BankReference   string
	RequestedBy     string                // fingerprint
}
type Adjustment struct {
	ID, SellerID, OrderID string
	Amount                int64
	Reason                paymentv1.AdjustmentReason
	CorrectsBatchID       string
	Item                  ReconciliationSubject
	BankReference         string
	CreatedAt             time.Time
}
type AdjustmentResult struct {
	Adjustment
	AlreadyBooked bool
	Settled       []ReconciliationSubject
}
type ListPosition struct { At time.Time; ID string }
type CorrectionStore interface {
	TargetExists(ctx context.Context, in AdjustmentAsked) (bool, error)
	CreateAdjustment(ctx context.Context, in AdjustmentAsked) (AdjustmentResult, error)
	ListAdjustments(ctx context.Context, sellerID string, after ListPosition, limit int) ([]Adjustment, int64, error)
	ListOpenDebts(ctx context.Context, after ListPosition, limit int) ([]OpenDebt, int64, error)
	OpenDebtOf(ctx context.Context, sellerID string) (SellerDebt, bool, error)
	ListOpenItems(ctx context.Context, f ItemFilter, after ListPosition, limit int) ([]OpenItem, int64, error)
}
var ErrAdjustmentKeyTaken, ErrAdjustmentTarget, ErrAdjustmentAlreadyMade, ErrAdjustmentBookingMissing,
	ErrAdjustmentPayoutOpen, ErrAdjustmentReferenceTaken, ErrAdjustmentAboveDebt, ErrAdjustmentSellerErased error

// store/debts.go
type OpenDebt struct { SellerDebt; Amount, OpenPayouts int64 }

// store/reconciliation_items.go
type ItemFilter struct { SellerID, OrderID string } // each may be empty
type OpenItem struct {
	ReconciliationSubject
	SellerID, OrderID            string
	Amount                       int64
	BookingMissing, CompareAgain bool
	FirstSeen                    time.Time
}

// store/reconcile_wallet.go
type SettledItem struct {
	Rule, SubjectID, Ours, Theirs, SellerID string
	Amount int64 // of the correction that stored it, with every correction of that correction
}
type ItemAmount struct {
	Rule, SubjectID, Ours, Theirs, SellerID, OrderID string
	Amount int64
}
func (b *ReconcileBooks) SaveAmounts(ctx context.Context, startedAt time.Time, amounts []ItemAmount) error
func (b *ReconcileBooks) SettledItems(ctx context.Context, rules, subjects []string) ([]SettledItem, error)
func (b *ReconcileBooks) CorrectedOrders(ctx context.Context, from, to time.Time, after string, limit int) ([]string, error)
func (b *ReconcileBooks) AdjustmentErrors(ctx context.Context, from, to time.Time, ids []string) ([]BookError, error)
func (b *ReconcileBooks) DebtErrors(ctx context.Context, from, to time.Time, subjects []string) ([]BookError, error)
func (b *ReconcileBooks) ErasedWalletErrors(ctx context.Context, from, to time.Time, subjects []string) ([]BookError, error)
```

Both stores share the pure parts in `store/adjustment.go`: `kindOfReason`, `sameRequest`, `orderOfSubject` (the part before `/`; empty for PAYOUT_ENTRY), `explainedBy(batch)` and `withinDebt(balance, amount)`, which a write-off and the repayment of an erased seller ask. The in-memory store has no nightly run, so its tests put the items in. Words in the tables are `enumtext.Of`.

## The call `CreateAdjustment`

1. No principal: UNAUTHENTICATED. Not a user with `wallet.adjust`: PERMISSION_DENIED, services included.
2. `seller_id` is the caller: PERMISSION_DENIED.
3. Fields. Each fault is INVALID_ARGUMENT:

| Field | Rule |
|---|---|
| `seller_id` | 1 to 64 characters |
| `amount` | not 0, at most 9007199254740991 either way; above 0 for DEBT_REPAID and DEBT_WRITTEN_OFF |
| `reason` | one of the three |
| `idempotency_key` | 1 to 64 of `[A-Za-z0-9._:-]`, the pattern of `RequestPayout` |
| target | WRONG_BOOKING: a batch id, or an item with a known rule and a subject; batch id and subject are 1 to 200 of `[A-Za-z0-9._:/-]` after trimming. The other two: none |
| `also_settles` | WRONG_BOOKING: at most 20, each SETTLEMENT_ENTRY, COD_SHARE or UNDO_BATCH with a subject of the same form; after trimming none twice and none equal to the item of the target. ORDER_ZERO is judged by the amount, and PAYOUT_ENTRY has no order. The other two: none |
| `bank_reference` | DEBT_REPAID: 1 to 64 of `[A-Za-z0-9._:/-]` after trimming. The other two: empty |

4. `TargetExists` for WRONG_BOOKING: the batch is in `ledger_batches`, or the item in `reconciliation_items`, resolved or not. Otherwise `ADJUSTMENT_TARGET_UNKNOWN` without an audit entry, so a text that was pasted by mistake never reaches the audit, which is not erased. Neither table loses rows, so a repeat passes here. Whose the target is, and whether it is open, is decided in step 6.
5. Audit `payment.wallet_adjust` with the metadata of the contract. `key` is the idempotency key, `batch` or `rule` and `subject` the target, `also_settles` the number of further items. When the audit service is down: UNAVAILABLE, and nothing is written.
6. The transaction below.
7. One INFO line "wallet corrected" with the id of the adjustment, the reason, `already_booked` and the number of settled items.

### From request to event

| Reason | Guard, in this order, under the seller lock | Batch `adjustment:<id>` | Order | Event |
|---|---|---|---|---|
| any | the key is stored: same content, the first answer with `already_booked`; other content or another seller, `ADJUSTMENT_KEY_TAKEN` | – | – | – |
| WRONG_BOOKING, batch | above 0 for an erased seller: `ADJUSTMENT_SELLER_ERASED`; the batch exists, is of this seller and has an entry of SELLER, else `ADJUSTMENT_TARGET_UNKNOWN`; no correction of this seller names it or has stored the item that it explains, else `ADJUSTMENT_ALREADY_MADE`; each item of `also_settles` passes the checks of an item and has the order of the batch | `adjustment`: SELLER ±, ADJUSTMENT ∓ | of the batch | one, see below |
| WRONG_BOOKING, item | the same about the erased seller; the checks of an item, for the target and for each of `also_settles`, which has the order of the target | the same | of the subject | one |
| DEBT_REPAID | no DEBT_REPAID of this seller has the reference, else `ADJUSTMENT_REFERENCE_TAKEN`; `OpenDebtRow`, whose row, if any, is stored as `debt_id`; for an erased seller an amount of at most the debt, else `ADJUSTMENT_SELLER_ERASED`. No other limit | `repayment`: SELLER +, BANK - | – | one |
| DEBT_WRITTEN_OFF | no payout of this seller is PENDING or PROCESSING, else `ADJUSTMENT_PAYOUT_OPEN`; `OpenDebtRow`; a balance below 0 and an amount of at most the debt, else `ADJUSTMENT_ABOVE_DEBT` | `write_off`: SELLER +, ADJUSTMENT - | – | one |

**The checks of an item**, in this order:

| Check | Otherwise |
|---|---|
| unresolved, and `last_seen >= first_seen + ConfirmAfter` of `packages/go/pkg/reconcile`, passed as a parameter; its order or payout is his | `ADJUSTMENT_TARGET_UNKNOWN` |
| no correction of this seller has stored it with its present two texts; for ORDER_ZERO, which is never stored: no correction of this seller on this order is newer than `last_seen` of the item | `ADJUSTMENT_ALREADY_MADE` |
| its booking is not missing: SETTLEMENT_ENTRY needs the batch `sale:<order>`, whoever its seller is; COD_SHARE the row in `cod_sales`; UNDO_BATCH an undo that is BOOKED | `ADJUSTMENT_BOOKING_MISSING` |

- **The same content** is seller, amount, reason, target, bank reference and the set of `also_settles`. An item that the batch of the target explains is dropped from the set first, on both sides, so the stored items are enough to compare. An item that is named twice, or that is the target, never comes here: step 3 refuses it.
- **Once.** Until the next comparison the item still stands there, and a second member could book it again. To change a correction that was wrong, staff name its batch `adjustment:<id>`, which also works once. ORDER_ZERO speaks about an amount, so after a later run that still finds the order wrong it can be named again. An item whose texts changed since is a new fault and can be named again.
- **`OpenDebtRow`** gives the open row and the balance. It stores the row that a seller below 0 should have and does not, and tells nothing. A refusal after it rolls the row back.
- **His**: `ledger_batches`, `cod_sales`, `released_orders` or `payment_undos` has the order with this seller; for PAYOUT_ENTRY `payout_requests` has the payout with him.
- The event is the one of `AfterEntries` with the reason: DEBT_OPENED, DEBT_CLOSED or CORRECTED, never two and never none, except for an erased seller, who gets none.

### What is settled

Written into `wallet_adjustment_items` with both texts, for WRONG_BOOKING only:

| Target | Items |
|---|---|
| an item | this item, unless its rule is ORDER_ZERO |
| a batch | the item that it explains, when it is unresolved and its booking is not missing; two runs are not needed here, because the batch is the target |
| either, with `also_settles` | each of these items too |

| Batch | Explains |
|---|---|
| `sale` | SETTLEMENT_ENTRY of its order |
| `cod_sale` | COD_SHARE of its order |
| `undo`, `cod_undo`, `compensation`, `compensation_cash`, `compensation_back` | UNDO_BATCH `<order>/<reference>` |
| `payout`, `payout_back`, `payout_unclaimed` | PAYOUT_ENTRY of its reference |
| `fee`, `adjustment`, `repayment`, `write_off` | nothing |

Nothing else of the order is settled, so a fault that nobody repaired stays in the list. One undo is one item: its text holds all faults of its batches, and one correction carries their sum.

The items are read before the batch is written. `settled_items` names them without `order_zero`: that rule is judged by the amount and not by the text, so nobody can promise it before the next comparison. An item of `order_zero` is not stored at all: the row of the correction names it, and the comparison reports the order as long as its amount is wrong, also when two corrections bring back the texts of an earlier night. A repeat with `already_booked` reads the stored items of the first correction and names the same ones, because the page lists them after a lost answer.

An item closes at the next run. Until then `ReconciliationOpenItems` keeps firing; the runbook names the command that runs it at once.

## The open items and their amounts

`ListReconciliationItems`, for `wallet.adjust`, gives the unresolved items of the five rules that two runs confirmed, oldest first, of one seller or order when the request names one. An item that a correction of its seller has settled is left out at once and not only after the next run.

The nightly run knows what each side should be, so it also knows what the wallet lacks. At its end it stores one row for each difference of the five rules in `reconciliation_amounts`, before the job stores the items:

| Rule | Seller | Amount |
|---|---|---|
| `settlement_entry`, `cod_share` | of the order | the SELLER entry that the sale should have less the one that it has; a batch of another seller counts as 0 |
| `undo_batch` | of the order | the same, added up over every batch of the undo that is wrong, missing or not wanted, and over compensations that were not taken back |
| `order_zero` | of the order | what the booked undos say that Agora compensates, less the sum of his entries of the order, corrections included |
| `payout_entry` | of the payout | the same as for a sale, added up over the batch of the payout and its way back, 0 wanted for a way back to Agora |

- From all but `order_zero` the run takes off what was corrected before: the corrections of this seller that stored the item, each with the corrections of itself (`adjustment:<id>`, followed to the end). So a second fault of an undo proposes only the second amount.
- 0 means that the wallet is right and only accounts of Agora are wrong. That is a bug and no correction. The list shows it, because the item stays open.
- `booking_missing` is the check of "The checks of an item", so the page does not offer what the call refuses.
- `compare_again` is set when a correction of this seller on this order is newer than `compared_at`, or when the texts of the amount are not those of the item. `compared_at` is the clock of the database before the first read of the run, so a correction that ran beside it counts as newer. The amount could then be one that was repaired already.
- The amount is a proposal. The call takes what staff send and compares it with nothing; the next run judges the result.
- The run overwrites a row with each difference and deletes the rows of items that it no longer finds.

A sale that was booked for the wrong seller gives one item, for the right seller. What the wrong one has too much opens from the line of his wallet, with minus `batch_amount`.

## Transactions and locks

| Transaction | Steps; new ones in **bold** |
|---|---|
| `CreateAdjustment` | lock seller; row by key; `AccountErased`; target and items, or reference, open payouts and `OpenDebtRow`; INSERT row; INSERT items; `books.Write`; `AfterEntries`; commit. A violation of `wallet_adjustments_idempotency_key_key` is `ADJUSTMENT_KEY_TAKEN`: two sellers with one key hold two locks. The indexes for batch and reference are of one seller and so behind his lock; they only guard against a bug |
| `inUndoTx` (`BookUndo`, `MoveUndoCash`, `CreditSettlement`, `CreditCodShare`) | as today; **`Write` notes each new batch with an entry of SELLER; after `run`, when there is one, `AfterEntries` with all of them in their order**; commit. The in-memory one calls `save()` before `run` and restores when `run` or `afterEntries` fails |
| `ReleaseOrder` | lock seller; INSERT; **when a row was inserted: sum of the SELLER entries of the order that this seller owns; above 0: `TellBalance`**; commit |
| `ListOpenDebts` | REPEATABLE READ, READ ONLY: page, count, balances, open payouts |

Order of locks: seller, then the debt row inside `OpenDebtRow` and `AfterEntries`. `AfterEntries` reads the clock after the seller lock and takes no time from here. `CreateAdjustment` reads batches, undos, cash sales, releases, payouts and items without a lock; a payout is asked for and decided under the same seller lock. It takes no order or payment row, so it cannot meet `inUndoTx` in a deadlock. `inUndoTx` holds the seller lock whenever `Write` was called; one transaction touches one seller, and a second one in the list is an error that rolls back.

| Race | What decides |
|---|---|
| Two corrections of one item for one seller | the seller lock; the second reads the stored texts: `ADJUSTMENT_ALREADY_MADE` |
| Two corrections of one batch with two keys | the seller lock; the second finds the first: `ADJUSTMENT_ALREADY_MADE` |
| Two repayments with one bank reference | the seller lock: `ADJUSTMENT_REFERENCE_TAKEN` |
| A write-off against a request for a payout or its decision | the seller lock. Below 0 nobody can ask for a payout; one that is open refuses the write-off until it has ended |
| One key for two sellers at once | the UNIQUE constraint |
| A repayment against a sale that covers the debt | the seller lock; after the sale the repayment is booked without a debt and goes into the wallet |
| A correction against the nightly run | no lock. A run that read before the correction stores the old texts again, and the next one leaves them out. If it found new texts in that moment, the item is reported again, which is right |
| A correction above 0 against the erasure | the seller lock; after the erasure it is refused |
| A release against the credit | the seller lock. The credit first: `ReleaseOrder` tells it. The release first: the sum is 0, and `AfterEntries` tells it with the batch `sale:<order>` of this seller, and with no other batch: a correction or a compensation after the release never does. One event id in both |

### Who looks at the debt

`store/debt_writers_test.go` reads the sources of `payment` and lists each function that calls `books.Write`:

| Function | Calls `AfterEntries` | Otherwise why not |
|---|---|---|
| `(*pgUndoTx).Write` | in `inUndoTx`, once | |
| `(*PostgresCorrections).CreateAdjustment` | itself, once | |
| `returnPayout` | in `ResolvePayoutTx`, once, for a batch with an entry of SELLER and so not for `payout_unclaimed`; the change `payout-states` | |
| `RequestPayoutTx` | no | takes at most the withdrawable money |
| `ChargeFee` | no | takes at most the balance |

A function that is not in the table, a row without its function and a missing or second call fail the test.

## Lists

| Read | SQL | Index |
|---|---|---|
| corrections, all | `WHERE (created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3` | `wallet_adjustments_created_idx` |
| corrections of one seller | the same with `seller_id = $4`, a text of its own | `wallet_adjustments_seller_idx` |
| open debts | `WHERE closed_at IS NULL AND (opened_at, id) > ($1, $2) ORDER BY opened_at, id LIMIT $3` | `seller_debts_age_idx` |
| their balances | `SUM(amount) … WHERE account = $1 AND owner_id = ANY($2) GROUP BY owner_id` | `ledger_entries_seller_idx` |
| their open payouts | `SUM(amount) … WHERE seller_id = ANY($1) AND status = ANY($2) GROUP BY seller_id`, PENDING and PROCESSING | `idx_payout_requests_seller_id` |
| debt of one seller | `WHERE seller_id = $1 AND closed_at IS NULL` | `seller_debts_open_uidx` |
| stored key | `WHERE idempotency_key = $1` | its UNIQUE constraint |
| target and further items | `WHERE (rule, subject_id) IN (SELECT * FROM unnest($1::text[], $2::text[]))` | the primary key of `reconciliation_items` |
| correction of a batch | `WHERE corrects_batch_id = $1 AND corrects_batch_id IS NOT NULL` | `wallet_adjustments_batch_uidx` |
| repayment with a reference | `WHERE seller_id = $1 AND bank_reference = $2 AND bank_reference <> ''` | `wallet_adjustments_repaid_uidx` |
| a payout that is open | `EXISTS … WHERE seller_id = $1 AND status = ANY($2)` | `idx_payout_requests_seller_id` |
| orders of the corrections of a period | `SELECT DISTINCT order_id … WHERE created_at >= $1 AND created_at < $2 AND order_id <> '' AND order_id > $3 ORDER BY order_id LIMIT $4` | `wallet_adjustments_created_idx` |
| open items | `WHERE resolved_at IS NULL AND rule = ANY($1) AND last_seen >= first_seen + $2 AND (first_seen, rule || '/' || subject_id) > ($3, $4)`, left join of `reconciliation_amounts` by its key and equal texts; with a seller or an order a text of its own | `reconciliation_items_unresolved_idx`: it holds only what is unresolved |
| settled items of a repeat | `WHERE adjustment_id = $1 ORDER BY rule, subject_id` | the primary key of `wallet_adjustment_items` |
| settled texts | `JOIN unnest($1::text[], $2::text[]) USING (rule, subject_id)` | `wallet_adjustment_items_subject_idx` |

20 rows by default, at most 100. The cursor is `a:<nanoseconds>:<id>` or `d:<nanoseconds>:<id>` in base64, as for payouts; a malformed one, or one of the other list, is INVALID_ARGUMENT. `total` counts the filter.

A debt whose balance is 0 or more at the moment of the read is a fault of the books. It is left out of the page with an ERROR line that names the debt, and `seller_debt` reports it.

`GetWalletBalance` reads the open row only while the balance is below 0. When there is none, the field stays unset and the amounts are still answered. The seller reads his own, staff with `wallet.view` any.

## Nightly comparison

**One difference per subject.** At the end of `Money` the differences of one rule and subject become one: their pairs sorted and without repeats, each side joined with "; ". Then the settled ones go: rule, subject and both texts equal to a row of `wallet_adjustment_items`. `order_zero` is skipped by this filter, and no row names it.

**Texts.** `batchText` takes the seller of the order and writes "of another seller" when the batch has another one, in place of his id. No text of a rule names a person.

**`order_zero`.** When the order has a batch of the kind `adjustment`, the rule compares only the wallet:

- The entries of the seller of the order, the correction included, sum to what Agora compensates. That is the sum of the compensations that `batchesOf` gives for the booked undos, with the goodwill refunds left out when an undo ended the order, as `compareUndoBatches` does. The stored COMPENSATION is not read: when it is the fault, the right correction would break the rule for ever.
- The commission in this sum is the one that the sale should have, as `compareSettlement` computes it. Otherwise a corrected commission would count as a fault of the compensation.
- The entries of every other seller of the order sum to 0. So a sale that was booked for the wrong seller and given to the right one is still found when the order is undone and the wrong one kept it.
- The other accounts keep what was wrong, with its counter value in ADJUSTMENT.
- The texts are "seller 1000, another seller 0" / "seller 0, another seller 0".

**Not compared.** The rule speaks only when the undos took the whole value, the shipping fee included. An order whose goods were all returned while the buyer does not get the fee back is not added up; `undo_batch` still compares each of its batches. The plan (section 11) names this case; see "Decisions".

The step `correctedOrders` of `Money` compares the orders of the corrections of the period too. A wrong line of an order that ended months ago is so found in the next night.

**`payout_entry`.** The texts come from `PayoutErrors` of `payout-states`: one for each part that is wrong, without the status of the payout, which still moves. So a corrected payout stays away when it is paid, and comes back when its way back is wrong.

| Rule | Read | Subject | Texts |
|---|---|---|---|
| `adjustment_entry` | ids of the rows and of the batches of the three kinds created in the period, and the open items; then rows and batches of all these ids in one snapshot | the id of the adjustment | the row with reason and amount, or "no row" / the batch, or "no batch" |
| `seller_debt` | sellers with a batch in the period, with an open row, or of an open item, in one statement | the debt; without a row the batch | "balance of -5000" / "no open debt", or "open debt with a peak of 4000" |
| `erased_wallet` | `erased_accounts` erased in the period or with a batch in it, and those of open items | the batch | "balance of 5000" / "0, the account is erased" |

- The batch as a subject is the last one with an entry of SELLER, so that a correction can name it. While the seller is still wrong, an open item keeps its batch. Otherwise each new sale would make a new subject, and no item would ever be seen by two runs.
- `openItems` gives the open items of the three rules to these reads; `Rules` holds them, so the gauge does.

## Texts for people

Notices 154 to 158 are in the contract. Which one this change causes:

| Fact | Notice |
|---|---|
| `ReleaseOrder`, or a credit after it | 154 |
| refund or correction that opens a debt | 155 |
| sale, compensation, repayment, write-off or correction that closes one | 156 |
| correction without either | 157 above 0, 158 below 0 |

The texts of the eight refusals for the admin app are in the contract. Messages of the service, for the log of a caller:

| Reason | Message |
|---|---|
| `ADJUSTMENT_KEY_TAKEN` | the key was used for another correction |
| `ADJUSTMENT_TARGET_UNKNOWN` | no such batch or confirmed item of this seller |
| `ADJUSTMENT_ALREADY_MADE` | the target was corrected before |
| `ADJUSTMENT_BOOKING_MISSING` | the booking is missing, send its event again |
| `ADJUSTMENT_PAYOUT_OPEN` | the seller has an open payout |
| `ADJUSTMENT_REFERENCE_TAKEN` | the bank reference has repaid before |
| `ADJUSTMENT_ABOVE_DEBT` | the write-off is above the debt |
| `ADJUSTMENT_SELLER_ERASED` | the account of the seller is erased |

Each rule in `adjustmentRules()` has a fixed `Message`; an empty one would answer with the text of the error. INVALID_ARGUMENT names the field and never its value. Every other error of `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems` and `ListSellerDebts` goes through `grpcx.Status`, which answers INTERNAL "internal error" and logs the cause in `payment`. No handler builds an INTERNAL status itself. A wrapped error names no seller or reference, because the log of `payment` may not hold them either.

## Runbook

`docs/runbooks/reconciliation.md`:

- The sentence "until M8 there is no legal way to correct a wallet" goes. New section "Correct a wallet", in this order:
  1. Send a missing event again. A wallet is never corrected for a booking that its event would still write; the call refuses it. Find the bug. A cash part is asked for again.
  2. Run the comparison for the period of the order before a line without an item is corrected. Without an item nothing is settled, and the next night would report the batch. An item can be named after two runs at least 15 minutes apart.
  3. The form opens with the amount: what the seller should have less what he has, earlier corrections included. Check it against the order and change it when it is wrong. An item without an amount has a right wallet: open a bug. "Chạy đối soát trước" means that the order was corrected since the last run. One undo is one item with all its faults, and one correction carries their sum.
  4. Where: the item in `/admin/adjustments` or in `/admin/wallets`. A line of the wallet only when no item names the fault, for example for the wrong seller of a sale: the form then opens with the whole batch taken back. Only the named item is settled. Tick a further item of the same order only when it is the same fault under another rule.
  5. Each batch and each item is corrected once. To change a correction, correct its own batch `adjustment:<id>` from its line in the wallet. An item of `order_zero` can be named again after the next run.
  6. The command that closes the items at once.
- Under each of the five rules that can be named: when a correction is the answer. `order_zero` also speaks when an order with a corrected commission is undone later: the undo took back the wrong commission, so the correction has to go back as well.
- The five rules that can be named have their seller in the list of the page. For the others, beside each rule whose text names no seller, the query that gives him. Run it in `payment_db`:

| Subject | Query |
|---|---|
| a batch (`erased_wallet`, `seller_debt` without a row, `ledger_batch`) | `SELECT seller_id FROM ledger_batches WHERE batch_id = '<subject>'` |
| a payout (`payout_entry`) | `SELECT seller_id FROM payout_requests WHERE id = '<subject>'` |
| a debt (`seller_debt`) | `SELECT seller_id FROM seller_debts WHERE id = '<subject>'` |
| a correction (`adjustment_entry`) | `SELECT seller_id FROM wallet_adjustments WHERE id = '<subject>'` |
| an order, or an undo by the part before `/` | `SELECT DISTINCT seller_id FROM ledger_batches WHERE order_id = '<order>'`, and the same for `cod_sales`, `released_orders`, `payment_undos` |

- **A sale that was booked for the wrong seller** takes two corrections, one right after the other and before the next nightly run. First the right seller, through the item `settlement_entry`: he needs a batch, a cash sale, a release or an undo of this order with his id. Then the wrong one, through the batch `sale:<order>`. In the other order the item can close before the right seller has his money, and then nothing names him. "Once" counts for each seller. Without anything of the order with the right seller, wait for its release or open a bug, and correct nobody yet.
- `adjustment_entry`: a bug. `seller_debt`: a bug; the row follows with the next entry of the seller. `erased_wallet`: take the balance out with a correction below 0 that names the batch of the item; when that batch was corrected before, name the batch of that correction. The form opens with the amount of the batch; change it to the balance.
- Section "A seller pays a debt back": look for the transfer and book all of it, also when it is more than the debt or when sales have covered the debt since; the rest stays in his wallet. Only for an erased seller book at most the debt and send the rest back from the bank account. One bank reference repays once; when it is refused, read the corrections of this seller. A repayment that was booked with a wrong amount is never booked again: correct its own batch `adjustment:<id>` by the difference.
- Section "Write off a debt": decide the open payouts of the seller first. When the bank returns a payout after a write-off, the returned money is his to withdraw although Agora gave up the debt for it: correct the batch `adjustment:<id>` of the write-off by minus the smaller of both amounts.
- Section "A transfer was made for a payout that failed" (`PAYOUT_MONEY_IS_BACK`): search the statement of the bank for the transfer code of the payout. When the money left, open the line of the way back in the wallet; the form holds the batch `payout:<id>:back` and minus the amount. The batch names the payout and the payout its code, so nothing else has to be written down. When an item of `payout_entry` of this payout was corrected before, the batch is refused with `ADJUSTMENT_ALREADY_MADE`: correct the batch `adjustment:<id>` of that correction by minus the amount. When the payout is in the list "Tiền trả về không có chủ", its money went to Agora and no wallet is corrected: the payout stays in that list, and a ticket holds the fact.
- `payout_entry` with the states of the contract.

`docs/runbooks/alerts.md`: one paragraph at `ReconciliationOpenItems`: after a correction the alert ends with the next run.

## Worked numbers

| Before | Call | After |
|---|---|---|
| sale of 475000, balance 475000 | WRONG_BOOKING -495000 on `sale:<order>` | balance -20000; debt with the cause CORRECTION, the order and a peak of 20000; DEBT_OPENED |
| then | DEBT_WRITTEN_OFF 20001 | `ADJUSTMENT_ABOVE_DEBT` |
| then | DEBT_WRITTEN_OFF 20000 | balance 0; DEBT_CLOSED with 20000 and the reason |
| debt of 20000 | DEBT_REPAID 30000 | balance 10000; DEBT_CLOSED with 20000 and the reason DEBT_REPAID; the line in the wallet has 30000 |
| debt of 20000, then a sale of 30000, balance 10000 | DEBT_REPAID 20000 | balance 30000; no `debt_id`; CORRECTED with 20000 |
| erased seller at -20000 | DEBT_REPAID 20001 | `ADJUSTMENT_SELLER_ERASED`; 20000 is booked |
| undo batch with 1 dong too little, order undone as a whole, seller at +1 | WRONG_BOOKING -1 on the item UNDO_BATCH | seller 0; `undo_batch` left out, `order_zero` holds |
| the same with -2 | | seller -1; `undo_batch` left out, `order_zero` reports again and proposes +1 |
| seller at +1000 of an order undone as a whole | WRONG_BOOKING -1000 on the item ORDER_ZERO, later +1000 on the batch of this correction | `order_zero` holds after the first and reports again after the second, with the texts of the first night |
| sale of 475000 undone as a whole at Agora's cost, compensation missing, seller at 0 | WRONG_BOOKING +475000 on the item UNDO_BATCH | seller 475000, as the undo says that Agora compensates; `undo_batch` left out, `order_zero` holds |
| two undos, each 10000 too low | WRONG_BOOKING +10000 on the batch of the first | the item of the first is settled, the one of the second is reported again |
| balance -2000 without a row | DEBT_REPAID 500 | the row opens with the newest batch that took from him and a peak of 2000; balance -1500; CORRECTED |
| balance -475000 after a refund, payout of 475000 PENDING | DEBT_WRITTEN_OFF 475000 | `ADJUSTMENT_PAYOUT_OPEN`; after the rejection the balance is 0 and the debt is closed |

## Decisions

- **A store of its own and an option of the service.** 14 files build the service, and three lanes change them at the same time. A call without the option answers INTERNAL, and a test of the running service proves the wiring.
- **The debt is looked at in `inUndoTx` and not after each `Write`.** An undo that Agora bears writes a minus and then a plus.
- **The comparison joins what it finds about one subject.** Otherwise a correction would settle the first fault of an undo, and the second would show the next night as if it were new.
- **Settling by text and not by amount.** An amount would need a rule for every kind of fault. The text says exactly what staff have seen.
- **The kept shipping fee is not compared.** The step M6 left it to M8 (plan, section 11). It would need the value that is still open after all goods went back, split between wallet and cash, and the answer of the owner to Q6 of M6 about a fee that Agora gave. Each batch is compared already, so only a fault of the sum would stay unseen. M6 writes the point into `BACKLOG.md`.
- **The amounts are stored at night and not parsed from the texts.** A text is for people. A table of its own leaves the package `reconcile`, which `order` uses too, as it is.
- **No limit on the amount.** A wrong booking has no natural one. The page asks for a confirmation, and the seller is told.
- **The kind of a batch decides which item it explains.** A sale with the wrong kind can show under two rules. Staff then name the second item, and nothing is guessed.
- **A batch does not settle an item whose booking is missing.** The event would still write, so the item has to stay until it has.
- **The target is looked up twice.** Before the audit only for its existence, because a repeat must still get its first answer after the item has closed. Under the lock for everything else.

## Merge with M6 and M7

- The new tests of both steps in `contexts/payment` ("New tests of M6 and M7" in the contract) take the argument `money` and the calls of `AfterEntries`. `payout-states` adapts them when it merges after M6 and M7; what is left is done here.
- `TestOneUndoStaysWithinItsStatements` has 14 on `main`. This change raises it by the statements of `AfterEntries` for an undo that opens no debt, and M7 adds none. Whoever merges second keeps the higher number.
- A new writer of an entry that M6 or M7 brings fails `TestEveryWriterOfASellerEntryLooksAtTheDebt` and gets its row.

## Owner questions

None is open. W1 and W2 of the contract ("Settled by the owner") are the answers to what this design asked before.
