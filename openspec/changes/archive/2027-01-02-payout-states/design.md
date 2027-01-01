## Context

`P` = `contexts/payment/payment/internal`, `MIG` = `contexts/payment/migrations/payment`. Read at `63a3d75f5` on 2027-01-01.

Names, numbers, the tables "The states of a payout" and "Repeats and wrong order", the words and the release order are in `openspec/changes/seller-money-contract/design.md` ("the contract" below). This file fixes what is inside this lane.

What the code does today:

- `ResolvePayoutTx` (`P/store/payout_tx.go:90`) compares only the status for a repeat, checks ban and cover at COMPLETED, and writes no event.
- `returnPayout` (`:149`) wants the batch `payout:<id>` and writes `payout:<id>:back`. `books.Write` compares seller, order, reference and lines, not the kind.
- `EraseSellerPayouts` (`P/store/obligations.go:34`) is one UPDATE without the seller lock, and "Đã xóa" in the columns is the only mark of an erasure.
- `toAdminPayout` (`P/rpc/payout_queue.go:46`) shows the full number for PENDING only, so nobody could transfer after an approval.
- `PayoutErrors` (`P/store/reconcile.go:324`) finds payouts by `created_at` or `resolved_at` and wants a way back only for REJECTED.

## Migration `0013_payout_states`

Up: the text of the contract, word for word. The UPDATEs stand before the constraints in the same file.

Down, in this order:

```sql
ALTER TABLE payout_requests
    DROP CONSTRAINT payout_requests_unclaimed_check,
    DROP CONSTRAINT payout_requests_reject_check,
    DROP CONSTRAINT payout_requests_failure_check,
    DROP CONSTRAINT payout_requests_approved_check,
    DROP CONSTRAINT payout_requests_paid_check,
    DROP CONSTRAINT payout_requests_code_check,
    DROP CONSTRAINT payout_requests_status_check,
    DROP CONSTRAINT payout_requests_amount_check,
    ADD COLUMN resolution_reason VARCHAR(200);
UPDATE payout_requests SET account_number = 'Đã xóa', account_name = 'Đã xóa' WHERE seller_id IN (SELECT user_id FROM erased_accounts);
```

The typed reasons do not come back.

| Constraint | Refuses |
|---|---|
| `amount_check` | an amount of 0 or less |
| `status_check` | a status that the contract does not have |
| `code_check` | PROCESSING, COMPLETED or FAILED without a transfer code, PENDING or REJECTED with one, and a code of another form |
| `paid_check` | COMPLETED without `paid_at` |
| `approved_check` | PROCESSING, COMPLETED or FAILED without `approved_at`, PENDING or REJECTED with one |
| `failure_check`, `reject_check` | a code without its status, and the status without its code |
| `unclaimed_check` | an unclaimed payout that did not come back |

## Types

```go
// P/store/wallet.go
const PayoutStatusFailed = paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED

type PayoutRequest struct { // ResolutionReason goes; the columns of 0012 come with the contract
	AccountErased bool // read, not stored
}
type PayoutFilter struct { // exactly one is set
	Status       PayoutStatus
	TransferCode string
	Unclaimed    bool
}
ListPayouts(ctx context.Context, f PayoutFilter, after PayoutCursor, limit int) ([]PayoutRequest, int64, error) // replaces ListPayoutsByStatus
ResolvePayoutTx(ctx context.Context, id string, d PayoutDecision) (PayoutResolution, error)

// P/store/payout_tx.go
type PayoutDecision struct {
	Outcome       paymentv1.PayoutOutcome
	ReleaseBanned bool
	TransferCode  string // made by the service for APPROVED, never sent by a caller
	Failure       paymentv1.PayoutFailure
	RejectReason  paymentv1.PayoutRejectReason
	ActorFP       string // stored in approved_by and resolved_by
}
func NextPayout(cur PayoutRequest, d PayoutDecision, now time.Time) (next PayoutRequest, repeat bool, err error)

// P/store/obligations.go
func (r *PostgresWalletRepository) EraseAccount(ctx context.Context, userID string) error // replaces EraseSellerPayouts

// P/payment/payout.go
var ErrTransferCode = errors.New("transfer_code must be AGR and 12 capital letters and digits")
func newTransferCode() (string, error)                  // crypto/rand, the form of the contract
func checkTransferCode(code string) (string, error)     // trims, capital letters, then ^AGR[0-9A-HJKMNP-TV-Z]{12}$; for the search
func CheckPayoutDecision(d store.PayoutDecision) error
func (s *Service) ResolvePayout(ctx context.Context, payoutID string, d store.PayoutDecision) (store.PayoutResolution, error) // draws the code for APPROVED
func (s *Service) GetPayout(ctx context.Context, payoutID string) (store.PayoutRequest, error) // over GetPayoutRequest, which exists

// P/payment/payout_queue.go
func (s *Service) ListPayouts(ctx context.Context, f store.PayoutFilter, cursor string, pageSize int) ([]QueuedPayout, string, int64, error)
// QueuedPayout.CanComplete becomes CanApprove; MoneyShort is new

// P/events/user_erasure.go
type AccountEraser interface { EraseAccount(ctx context.Context, userID string) error }
```

- `payoutColumns` ends with `EXISTS (SELECT 1 FROM erased_accounts e WHERE e.user_id = payout_requests.seller_id)`, so each read, also `FOR UPDATE` and `RETURNING`, fills `AccountErased`. `ResolvePayoutTx` reads the row after it has the seller lock, and an erasure takes the same lock: the value cannot be old.
- `NewErasureConsumer` and the repository keep their names, so `P/app/app.go` of the next lane is not touched.
- `store.MaskedText`, `ErrResolutionReasonTooLong`, `maxResolutionReason` and `payoutOutcomeFromWire` go. `ErrPayoutNotResolvable` becomes `ErrPayoutStateChanged`; `ErrPayoutMoneyIsBack`, `ErrPayoutAccountErased` and, for a request, `ErrSellerErased` are new.
- The code comes in with the decision, so `NextPayout` stays pure. A repeat of the approval keeps the first code and drops the new one. Two equal codes fail at the unique index as INTERNAL and nothing is stored; the next click draws another one.

## One step of a payout

`NextPayout` is the two tables of the contract as one pure function. Both stores call it, so the fake cannot differ. It answers the new row with `version + 1` and `updated_at = now`, or a repeat, or one of two errors. It knows no money and no ban; those guards are in the store.

COMPLETED in every status but PROCESSING:

| Status now | Answer |
|---|---|
| COMPLETED | repeat |
| FAILED with RETURNED_BY_BANK | `ErrPayoutStateChanged`: a late retry of a fact that is known |
| FAILED with another code | `ErrPayoutMoneyIsBack`: a transfer was made and the money stands in the wallet again |
| PENDING, REJECTED | `ErrPayoutStateChanged` |

| From, outcome | To | Guard of the store, in this order | Batch | Columns | Event |
|---|---|---|---|---|---|
| PENDING, APPROVED | PROCESSING | `AccountErased` -> `ErrPayoutAccountErased`; `checkNotBanned` unless `ReleaseBanned`; `checkPayoutCovered` | none | `approved_by`, `approved_at`, `transfer_code` | `PayoutChanged` PROCESSING |
| PENDING, REJECTED | REJECTED | batch `payout:<id>` exists | way back | `reject_reason`, `resolved_by`, `resolved_at`, `unclaimed` | `PayoutChanged` REJECTED, `reject_reason` |
| PROCESSING, COMPLETED | COMPLETED | none | none | `paid_at`, `resolved_by`, `resolved_at` | `PayoutChanged` COMPLETED |
| PROCESSING, FAILED (1 to 5) | FAILED | batch exists | way back | `failure`, `resolved_by`, `resolved_at`, `unclaimed` | `PayoutChanged` FAILED, `failure` |
| COMPLETED, FAILED (6) | FAILED | batch exists | way back | the same; `transfer_code` and `paid_at` stay | `PayoutChanged` FAILED, `failure` |

Way back: `AccountErased` false gives `books.PayoutBackBatch`; true gives `books.PayoutUnclaimedBatch` and `unclaimed` = true. REJECTED and FAILED are the only steps that write a batch.

`resolved_by` and `resolved_at` name the last final step. When the bank returns a payout, the person who recorded the transfer stands in the audit.

Notices are written by `notification` from this event. The seller reads:

| Event | Code | Parameters |
|---|---|---|
| PROCESSING | 150 PAYOUT_APPROVED_SELLER | amount |
| COMPLETED | 151 PAYOUT_PAID_SELLER | amount |
| FAILED | 152 PAYOUT_FAILED_SELLER | amount, failure |
| REJECTED | 153 PAYOUT_REJECTED_SELLER | amount, reject reason |

The texts are in the contract, section "Words". None has the transfer code. A way back that closes a debt also gives DEBT_CLOSED (156) through `AfterEntries`.

## Transactions and locks

`ResolvePayoutTx`:

1. `SELECT seller_id` without a lock. None: `ErrPayoutNotFound`.
2. `lockSeller`.
3. The payout `FOR UPDATE`, then `SELECT clock_timestamp()` for `now`.
4. `NextPayout`. A repeat or an error ends here: nothing is written and no batch is built.
5. The guards of the table.
6. REJECTED and FAILED: the way back. When it has an entry of SELLER: `money.AfterEntries` with this batch and no time; it reads its own clock after the lock. `payout_unclaimed` moves nothing of the seller, so it is not called. A seller who stays below 0 and has no open debt gets his row here: this transaction took nothing from him, so the cause is the newest stored batch that did (contract, section Debts).
7. One UPDATE by id of all columns that a step can change, `RETURNING` the row.
8. `money.TellPayout(out)`. It writes nothing for an erased seller.
9. Commit.

`EraseAccount`, in one transaction:

1. `lockSeller`.
2. `INSERT INTO erased_accounts (user_id) VALUES ($1) ON CONFLICT DO NOTHING`.
3. `UPDATE payout_requests SET account_number = '', account_name = '' WHERE seller_id = $1 AND (account_number <> '' OR account_name <> '')`. Version and `updated_at` stay: the payout did not move.

Order of locks: seller, payout row, debt row. Neither takes the lock of an order or a payment.

`RequestPayoutTx` changes in two points:

- Under the seller lock, after the stored key and before the ban, it asks `AccountErased`: `ErrSellerErased`. A repeat of a key from before the erasure still gets its first payout, whose bank details are empty. Without this a request that waited for the erasure would store an account number that nothing empties again.
- It reads the stored row back, so that `version` and `updated_at` are those of the database.

| Race | What decides |
|---|---|
| FAILED eight times at once | the seller lock. The first writes, the others read FAILED and are repeats |
| COMPLETED by two members | the same. The second is a repeat and reads that the payout was already handled. Whether both made the transfer, only the statement of the bank says: both lines have the same code |
| COMPLETED after a colleague recorded NOT_SENT | the same. `PAYOUT_MONEY_IS_BACK`: the money is out of the bank and also back in the wallet, which must be corrected, or with Agora when the payout is unclaimed |
| APPROVED against REJECTED, COMPLETED against FAILED | the same. Exactly one goes through, the other is `PAYOUT_STATE_CHANGED` |
| a ban against an approval | the seller lock, as today. A ban after the approval stops nothing; the row shows `seller_banned` |
| a refund or a ruling after the approval | nothing: COMPLETED is recorded. The refund may have opened a debt, a ruling holds what is left; `money_short` shows both before the transfer |
| a request against the erasure | the seller lock. Request first: the erasure empties its row. Erasure first: the request is refused |
| erasure against a way back | the seller lock. Way back first: the money is in the wallet and the rule `erased_wallet` reports it. Erasure first: unclaimed |
| the same payout before and after an erasure | the status: a payout that came back is never built a second time with other lines |

## Calls

`ResolvePayout`, in this order: principal; `payout.decide` of a user, else `PERMISSION_DENIED`; `payout_id`; `CheckPayoutDecision`; `GetPayout`, else `NOT_FOUND`; the seller of the payout is the caller: `PERMISSION_DENIED`; audit; store. The request field `reason` is not read.

- Nobody decides his own payout, whatever the outcome. The seller of a payout never changes, so one read before the audit is enough, and the store needs no id of the actor. The message is "the own payout is decided by another member".
- An unknown payout is refused before the audit, so the audit holds only payouts that exist.

`CheckPayoutDecision` answers `INVALID_ARGUMENT`, before the audit:

| Fault | Message |
|---|---|
| outcome missing or unknown | outcome must be APPROVED, COMPLETED, FAILED or REJECTED |
| FAILED without a known failure | failure is required for FAILED |
| REJECTED without a known reason | reject_reason is required for REJECTED |
| a failure or a reject reason with another outcome | failure and reject_reason belong to FAILED and REJECTED |
| `release_banned` without APPROVED | release_banned is only for APPROVED |

| Refusal | Code | Error |
|---|---|---|
| `PAYOUT_STATE_CHANGED` | FAILED_PRECONDITION | `ErrPayoutStateChanged` |
| `PAYOUT_MONEY_IS_BACK` | FAILED_PRECONDITION | `ErrPayoutMoneyIsBack` |
| `PAYOUT_ACCOUNT_ERASED` | FAILED_PRECONDITION | `ErrPayoutAccountErased` |
| `SELLER_BANNED`, `SELLER_BALANCE_SHORT` | FAILED_PRECONDITION | as today, now at APPROVED |
| `PAYOUT_NOT_BOOKED` | FAILED_PRECONDITION | as today, at each way back |
| - | NOT_FOUND | `ErrPayoutNotFound` |
| - | PERMISSION_DENIED | `ErrSellerErased`, only from `RequestPayout`; "the account is erased" |

Every rule has a fixed `Message`, and an error without a rule is INTERNAL with the fixed text of `grpcx.Status`. So no text repeats an id, an amount, an account or a transfer code; the error itself, which can name a batch, goes only to the log of `payment`. The three new rows have the audience `admin`; the row `PAYOUT_NOT_PENDING` goes, and with it each mention in `contexts/payment`, tests included.

`rpcerr/rpcerr.go` is shared with `wallet-corrections`: this lane edits only the `ReasonPayout*` lines of the present block.

Audit `payment.resolve_payout`, target the payout: `outcome` always; `release_banned` = "true" when set; `failure` with FAILED; `reject_reason` with REJECTED. It says what staff tried; a repeat and a refusal by the store have an entry too, as today. A call that is refused before the audit has none.

`ListPayouts` wants exactly one of a known status, a transfer code (`checkTransferCode`) and `unclaimed`, else `INVALID_ARGUMENT`. Order, page size and cursor stay. The cursor names a place and not a filter.
`can_approve` is PENDING, not `Short()` and not `AccountErased`. It does not speak of the ban; `seller_banned` does. `can_complete` has the same value until the removals. `money_short` is PROCESSING and `Short()`: the money that is left does not cover what is held, by a refund or by a ruling of M7. It is false in every other state. `seller_balance` and `seller_banned` are filled for every row, in each state and with each of the three filters, as today.

Account number for staff: in full for PENDING and PROCESSING, otherwise the last 4 characters. An empty number stays empty. The account name is never masked, as today.
`toWirePayout` fills the new fields and leaves `resolution_reason` empty. The seller reads his own number in full, and the transfer code, the reasons and the times.

## Queries

| Read | SQL | Index |
|---|---|---|
| page by status | as today | `(status, created_at, id)` |
| by code | `WHERE transfer_code = $1 AND transfer_code <> ''`, one row or none | `payout_requests_transfer_code_uidx` |
| page of unclaimed | `WHERE unclaimed AND (created_at, id) > ($1, $2) ORDER BY created_at, id LIMIT $3` | `payout_requests_unclaimed_idx` |
| nightly | `WHERE (updated_at >= $1 AND updated_at < $2) OR id = ANY($3)` | `payout_requests_updated_idx` and the primary key |

`transfer_code <> ''` is written beside the parameter on purpose: a generic plan cannot know that `$1` is not empty and would not use the partial index without it. Each filter has its own SQL text and its own count. The count of one status reads all rows of that status, as today.

## Nightly rule `payout_entry`

`PayoutErrors` keeps its signature, so `P/reconcile/money.go` of the next lane is not touched. A payout is right when:

- its batch `payout:<id>` has the seller and the amount of the row;
- COMPLETED has a transfer code;
- REJECTED and FAILED have the batch `payout:<id>:back`, and the other three have none;
- that batch has the content **and the kind** of `PayoutUnclaimedBatch` when `unclaimed` is set, else of `PayoutBackBatch`.

The texts name only the part that is wrong:

| Part | Wrong when | Ours | Theirs |
|---|---|---|---|
| request | no batch, or other content | `payout of <amount>` | `no batch`, or `batch of <lines>` |
| code | COMPLETED without one | `a transfer code` | `none` |
| way back | missing, or other content or kind | `back to the seller: <amount>`, or `back to Agora: <amount>` when `unclaimed` is set | `nothing came back`, or `<kind> of <lines>` |
| way back | there is one, and the payout did not come back | `nothing came back` | `<kind> of <lines>` |

- A batch of another seller reads `batch of another seller: <lines>`. No text names a person. The lines come sorted by account, as `batchesWhere` reads them.
- One payout gives one `BookError`. Several wrong parts stand in the order of the table, each side joined with "; ".
- No text has the status. A correction stores both texts, and they must stay equal while the payout moves: a payout in PROCESSING whose batch is too small reads the same after COMPLETED. A new fault, for example a missing way back, changes the text and is reported.

The helper `payout` in `reconcile/money_test.go` gives a row the facts of its status; the rest of that file belongs to `wallet-corrections`.

`updated_at` moves with each step, so a payout that comes back weeks later is compared again. After `0013` all older rows are compared once.

## Decisions

- **One function for the table, two stores.** The fake repeats the state machine today and could drift with fifteen more cells.
- **Cover and ban are not read again at COMPLETED.** The money has left. A refused record would leave the payout in PROCESSING for ever.
- **A repeat of FAILED or REJECTED with another code keeps the first code.** The seller was told the first one.
- **KYC is not asked at the approval.** The plan names cover and ban only, and every approval would then need `verification`.
- **`AccountErased` is a part of the read and not a column of the payout.** The payouts from before the erasure read it without a second fact that could differ, and after it none is stored.
- **The own payout is refused in the handler and not in the store.** The handler knows the caller, the seller is fixed, and the raw id of the actor stays out of the store. Fingerprints could not be compared: they are equal for everybody where the secret is missing.
- **`PAYOUT_MONEY_IS_BACK` is a reason of its own.** As `PAYOUT_STATE_CHANGED` the page would close the dialog, and the warning about money that was paid twice would pass by as a toast.
- **The code is made at the approval and not at the request.** Before the approval nobody transfers, and a rejected payout needs none.
- **The code is random and not cut from the id of the payout.** A part of the id could meet another one, and the id would stand in the statements of banks.

## Merge with M6 and M7

Their new tests in `contexts/payment` merge without a conflict and can fail afterwards; the list is in the contract, "New tests of M6 and M7". After `main` was taken in, `TestAPendingPayoutMustCoverTheCashDebt` of `store/cash_debt_pg_test.go` approves instead of completing and reads `can_approve`, each direct call of a constructor in `store/cash_debt_pg_test.go`, `settlement/cash_debt_test.go` and `settlement/kept_compensation_test.go` gets `money`, and one case of M7 (payout of 300000, 69517 left, 144807 held) proves `money_short` for a payout that was approved before the ruling.

## Owner questions

None is open. The answers are in the contract, "Settled by the owner".
