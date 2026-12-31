## Context

`P` = `contexts/payment/payment/internal`. Tables, keys and the package `books` are in the design of `payment-answers-contract`. Today `P/store/ledger.go:283` names seven types to find held money, `:324` one for the fees, `P/store/payout_tx.go:159` updates a ledger row, and `P/store/order_settlement.go` (moved) names six.

## Reads

**Held and balance.** One query for many sellers, in the place of `sellerFundsSQL`:

```sql
WITH wanted AS (SELECT id, since, n FROM unnest($1::text[], $2::timestamptz[]) WITH ORDINALITY AS s(id, since, n)),
per_order AS (
    SELECT e.owner_id, e.order_id, SUM(e.amount) AS net
    FROM ledger_entries e WHERE e.account = $3 AND e.owner_id = ANY($1) GROUP BY e.owner_id, e.order_id)
SELECT COALESCE(SUM(p.net), 0)::BIGINT,
       COALESCE(SUM(GREATEST(p.net, 0)) FILTER (WHERE p.order_id <> '' AND r.order_id IS NULL), 0)::BIGINT,
       COALESCE((SELECT -SUM(e.amount) FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
                 WHERE b.seller_id = w.id AND b.kind = $4 AND b.created_at > w.since AND e.account = $3), 0)::BIGINT
FROM wanted w LEFT JOIN per_order p ON p.owner_id = w.id LEFT JOIN released_orders r ON r.order_id = p.order_id
GROUP BY w.id, w.since, w.n ORDER BY w.n
```

`$3` is `books.Seller`, `$4` `books.KindFee`. Payouts and fees have an empty `order_id`: they count in the balance and never in the hold. `cash_debts` of the plan's formula joins in M7. A compensation carries its order, so it is held and released with it; one that is booked after the release is free at once.

**The list.** A line is one counter account of a batch, seen from the seller, so with the sign turned. The table lives once in Go (`P/store/ledger_lines.go`) and goes into the query as three arrays:

| Kind | Account | Line (`WalletTransactionType`) |
|---|---|---|
| sale | buyer_money, xu_cost, voucher_cost | ORDER_SETTLEMENT, one line with their sum |
| sale, undo | commission | COMMISSION, COMMISSION_REVERSAL |
| cod_sale | xu_cost, voucher_cost | COD_PLATFORM_SHARE, one line |
| undo | buyer_money, xu_cost, voucher_cost | REFUND_DEDUCTION, XU_CLAWBACK, PLATFORM_VOUCHER_CLAWBACK |
| cod_undo | xu_cost, voucher_cost | COD_SHARE_REVERSAL, one line |
| compensation, compensation_cash, compensation_back | compensation | COMPENSATION |
| payout, payout_back | bank | PAYOUT |
| fee | fee | SUBSCRIPTION_FEE |

```sql
SELECT b.batch_id, l.type, b.reference_id, b.created_at, -SUM(e.amount)::BIGINT, COALESCE(p.status, 0)
FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
JOIN unnest($2::text[], $3::text[], $4::int[]) AS l(kind, account, type) ON l.kind = b.kind AND l.account = e.account
LEFT JOIN payout_requests p ON b.kind = ANY($5) AND p.id = b.reference_id
WHERE b.seller_id = $1 GROUP BY b.batch_id, l.type, p.status
ORDER BY b.created_at DESC, b.batch_id DESC, l.type LIMIT $6 OFFSET $7
```

The total counts the same groups. The lines of a batch add up to its SELLER entry, so the lines of a seller add up to his balance; a property test holds that. `WalletEntry.id` is `<batch_id>/<type>`, `reference_id` the one of the batch: the order for a sale, the undo for everything of an undo, the payout, the reference of a fee.
`entry_status`: a payout line has the status of its payout (PENDING and PROCESSING read PENDING, COMPLETED, REJECTED; the returned amount reads REJECTED, as today), every other line COMPLETED.

**Settlement of an order** (`P/store/order_settlement.go`): the entries of the order, grouped by kind and account. `ErrNotSettled` without a batch of kind `sale`, so a cash order stays NOT_FOUND until M8.

| Field | From |
|---|---|
| credited, xu_credited | sale: -(buyer_money + xu_cost + voucher_cost); -xu_cost |
| commission, rate | sale: commission; the rate of the batch |
| commission_reversed | undo: -commission |
| refund_deducted, xu_clawback, platform_voucher_clawback | undo: buyer_money, xu_cost, voucher_cost |
| compensation | -(sum of the account compensation) |
| net | the sum of the SELLER entries of the order |

**Xu income** (`P/store/xu_income.go`): the online half joins `ledger_batches` of kind `sale` to the settled payment by order id in the place of the credit row, with the same period by the time of the sale. The cash half takes the xu that went back from booked `payment_undos` of the channel `seller_cash` in the place of `cod_share_reversals`. The cash that a seller gave back is still not taken off, and a compensation is not xu income. Same figures, same limits.

## Writes

| Write | Batch | Notes |
|---|---|---|
| `RequestPayoutTx` | `payout` | seller lock, replay by key, ban, `CheckWithdrawable`, payout row, batch. `payout_requests.ledger_entry_id` stays NULL. The debit does not need a hash of the key any more: the unique `(seller_id, idempotency_key)` of the row is the guard |
| `ResolvePayoutTx` | none for COMPLETED, `payout_back` for REJECTED | under the seller lock and the row lock. A REJECTED payout without its batch `payout:<id>` is `ErrPayoutEntryMissing`, as today; `released_orders` is not involved |
| `ChargeSellerFee` | `fee` | seller lock; the stored batch first: same seller and amount answers `created = false`, anything else `ErrFeeReferenceConflict`; then the balance; `entry_id` is the batch id |

The tests of this change put a sale through `books.Write`, with a helper in `P/store/storetest`.

The in-memory twins stay for the unit tests. They read and write `memoryBooks` of `payment-answers-contract`, with batches that `books` builds. So the rules exist once; the twins only store.

**What this change leaves in place**, because files and tests of the old writers still call it: `insertLedgerOnce`, `entryByReference`, `LedgerEntry` with its type names, `AppendEntry`, `AppendEntryOnce`, `AppendReleased`, `AppendDebit`, `CreditWallet`; in the in-memory store `appendOnceLocked`, `byReferenceLocked`, `refunds` and `orderOfPayment`. Nothing of the wallet reads what they write. `undo-answers` removes them with their last caller.
So these tests are red at the end of this change and green at the end of `undo-answers`: they pay or refund through the service and then read the wallet. `store/{commission_holdback,commission_settlement,commission_reconcile,settlement_steps,wallet_property,payout_cover}_test.go`, the tests of `settlement` that read entries or a balance, `payment/payout_*_test.go`, `rpc/{wallet_balance,ledger_integrity,payout_queue}_test.go`, `app/restart_test.go`. The gate of this change compares the list of red tests with this one.

## Codes

- `P/store` uses the contract enums themselves: `PayoutStatus = paymentv1.PayoutStatus`, with the constants as names for them. A set lives once: `openPayouts = []int32{PENDING, PROCESSING}`. SQL gets them as parameters.
- `P/events/account_status.go` hands `identityv1.UserStatus` to the store; `payment_account_status.status` keeps the word of `enumtext.Of`, and `checkNotBanned` compares with `enumtext.Of(USER_STATUS_BANNED)`. A status that the build does not know is ignored, as today.
- `sqlguard.Find` over `P` runs in `P/store/sql_words_test.go`. This change clears the files it owns and runs the guard over them; `undo-answers` and `transfer-answers` clear the rest, and the last one switches it on for the whole unit.

## Races

| Race | What decides |
|---|---|
| Payout against a refund, a credit or a fee | the seller lock; each reads the sum after taking it |
| Two requests with one key | the seller lock, then the unique key |
| Payout against the release of an order | the release takes the seller lock; the payout sees it or not, never half |
| Fee twice at once | the seller lock, then the batch id |
| A page of the list against a new batch | offset paging as today: a line may show twice, none is lost to the total |

## Worked numbers

A seller has the sale of 456650 of order O1 (not released), 300000 of the released order O2, a requested payout of 200000 and a fee of 99000.

| Figure | Value |
|---|---|
| balance | 456650 + 300000 - 200000 - 99000 = 457650 |
| held | 456650 |
| withdrawable | 1000 |
| after a return of 82396 on O1 | balance 369515, held 368515, withdrawable 1000 |
| after O1 went to -5000 by a refund after its payout | held 0 for O1; the debt lowers the balance and frees nothing of another order |

The lines of the sale: ORDER_SETTLEMENT +479000, COMMISSION -22350. Of the return: REFUND_DEDUCTION -75290, XU_CLAWBACK -7106, PLATFORM_VOUCHER_CLAWBACK -10377, COMMISSION_REVERSAL +4638, together -88135.

## Decisions

- The typed lines are rebuilt at read and not written. One net line per batch would be simpler, but sellers would lose the commission line until the statement of M8.
- `reference_id` of a sale is the order. The seller knows it, and the payment id is on the payment page. It breaks one line of `payment-cumulative-refunds` and one e2e step, both changed in `undo-answers`.
- No status column in the ledger: an entry never changes, the payout does.
