## Why

The runbook of the nightly comparison sends staff to correct a wallet, and nothing in the system can do it: a wrong booking stays in the wallet of the seller and is reported every night for ever.
A wallet can fall below 0 after a refund. Nobody sees since when or why, no list names these sellers, and a seller who pays the debt back, or whom Agora forgives, cannot be booked. This is the part "corrections and debts" of step M8 of `plans/money-flows/plan.md`: finding 12 and sections 8 and 9.

initiative: money-flows

## What Changes

- Staff with `wallet.adjust` correct a wallet with `CreateAdjustment` for one of three reasons: a wrong booking, a debt that was repaid, a debt that Agora gives up. Each is one row, one balanced batch and one audit entry. Nobody corrects his own wallet.
- A wrong booking names its target: the wrong batch, or an item of the nightly comparison that two runs confirmed. The order of the correction follows from it. Each batch and each item is corrected once, also when a line was corrected before the comparison saw it; `order_zero` only when no other item of the order is open; and a booking that its event would still write is not corrected.
- The comparison no longer reports the item that a correction names, and further items only when staff name them, as long as their two texts stay the same. Every other fault of the order stays visible.
- A write-off is never more than the debt. A repayment is booked in full: what is above the debt, or comes after sales covered it, stays in the wallet. A write-off waits until the payouts of the seller have ended.
- Every correction carries the balance that the page showed. Another balance under the lock is refused, so two members or two open forms do not book one transfer twice side by side. After the balance was read again the same transfer can still be booked twice; only the list of corrections shows it.
- `ListReconciliationItems` lists the open items that a wallet can be corrected for, with the seller, the order and the amount that the nightly run worked out. So a correction opens filled in, and it has no note.
- `ListSellerDebts` lists the open debts by age, and `GetWalletBalance` names the cause of a debt and its day.
- Each transaction that writes an entry of a seller looks at his debt once, at its end. A test finds a writer that does not.
- `ReleaseOrder` announces the money of an order that is no longer held, once.
- Three rules are new in the nightly comparison: `adjustment_entry`, `seller_debt`, `erased_wallet`. `order_zero` also compares an order whose goods are all undone while its shipping is not: the seller keeps exactly that shipping, with the part of the platform voucher that paid it, plus what Agora compensates. For a corrected order it compares the wallet only. Its texts no longer name a seller, and each subject has one difference.
- The runbook says how to correct a wallet, and when not to.

## Capabilities

### New Capabilities
- `wallet-corrections`: how a wallet is corrected, how a debt is listed and ended, and what the seller is told of both and of released money.

### Modified Capabilities
- `money-reconciliation`: "The money of an order is compared undo by undo" gets the three rules, the changed ones and the exception for what was corrected.

## Impact

`contexts/payment/payment/internal`: new `store/{adjustment,debts,reconcile_wallet,reconciliation_items}.go`, `store/fake/{adjustment,debts,reconciliation_items}.go`, `payment/adjustment.go`, `rpc/{adjustment,adjustment_errors,debts,reconciliation_items}.go`; `store/{undo,released_order}.go` with their twins, `payment/{service,wallet_ledger}.go`, `rpc/wallet_ledger.go`, `reconcile/money.go`, `app/app.go`; in files that `payout-states` edits too, each its own block: the constants `ADJUSTMENT_*` at the end of `rpcerr/rpcerr.go`, `rpc/{refusal_reasons,error_table}_test.go`, and `reconcile/money_test.go` without the helper `payout`; `auditNamesWithoutAWriter` in `contracts/audit_catalogue_contract_test.go`; the rows `ADJUSTMENT_*` of `contracts/testdata/refusal-reasons.json`; `docs/runbooks/{reconciliation,alerts}.md`; README and `FEATURES.yaml` of `payment`.
No migration, topic, setting or synchronous call: tables, kinds, the rule of a debt and the events are in `seller-money-contract`.

## Non-goals

- The query behind `payout_entry`, the way back of a payout and its debt (`payout-states`). Only the text of the rule is here.
- Routes (`seller-money-access`), pages (`seller-money-in-admin-app`, `seller-money-in-seller-app`), notices (`notices-of-seller-money`), e2e (`seller-money-e2e-and-removals`).
- A second person (D6). `requested_by` and `approved_by` are stored; nothing asks for the second.
- Repairing a missing booking. Its event is sent again.
- The cash that the seller of a cash order has in his hand: `order_zero` compares the wallet only.
- Correcting the accounts of Agora. What is wrong there stays, and its counter value stands in ADJUSTMENT.
- Cash that a seller owes a buyer (`cash_debts`, M7).
- Collecting a debt: no reminder, no interest, no block of the shop.

## Non-functional requirements

- One correction is one transaction: row, settled items, batch, debt, event. A crash leaves all or nothing.
- Of any number of calls with one key, exactly one writes a batch.
- A transaction that writes no entry of a seller costs no further statement. One that does costs the statements of `AfterEntries` once, however many batches it writes.
- A page of debts, corrections or open items takes at most four statements, whatever its size.
- The three new rules read the sellers and corrections of the period, the open debts and the open items, and never all batches.
- No log line, event, error text (INTERNAL included), or text of an item holds the id of a seller, and no log line or error text an amount. The audit entry names the seller as its target, as the catalogue says.

## Data classification

personal data: `wallet_adjustments` has the id of the seller, readable with `wallet.adjust`, and no typed text and no reference of the bank; the two persons are stored as fingerprints and are in no answer. `reconciliation_amounts` has the id of the seller beside an item, readable with `wallet.adjust`. `seller_debts` has the id of the seller, readable with `wallet.view`, and his own debt by himself.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Agora's money | Elevation of privilege: a member of staff who sells adds money to his own wallet | His own wallet is refused before anything is written. Two members who help each other are not stopped until D6; both stand in the audit log |
| Agora's money | Tampering: a repeat or a second member books the same correction again | One key per form, and under the lock of the seller each batch and each item is corrected once |
| Agora's money | Tampering: two members book one bank transfer as two repayments | The second finds another balance than the one that its page showed and is refused. Who confirms after the reload, or opens the form after the first booking, can still do it: accepted with the wish for no typed reference. The form shows the latest corrections after the refusal, and the runbook says to read them first |
| Agora's money | Tampering: a write-off covers an open payout again, and the money of a refunded order leaves | Refused while a payout is PENDING or PROCESSING |
| Agora's money | Tampering: a wallet is corrected for a sale whose event comes later | Refused while the booking is missing |
| Seller's data | Information disclosure: a sentence or an account number is pasted into the field of the item and stays in the audit for ever | A character set without spaces, and only a target that exists reaches the audit |
| Agora's money | Tampering: a repayment is invented, and the seller withdraws it | Wanted by the owner for real transfers, so no limit stops it: it is audited first, is never for the own wallet, and the list of corrections shows it. Two members who help each other are not stopped until D6 |
| Agora's money | Mistake: a proposed amount is booked although the fault is repaired already: the order was corrected since the comparison, its line was corrected before the item existed, or one fault shows under `order_zero` too | The call refuses an item whose order was corrected since the last run; the run takes off corrections of a line and settles the item; `order_zero` is refused while another item of the order is open |
| Seller's money | Tampering: a mistyped order frees or holds money of another order | The order is taken from the target, and the target must belong to the seller |
| Books | Repudiation: a wallet changes and nobody knows why | Audit first and fail-closed; the row has reason, target and amount; the seller is told |
| Nightly comparison | Tampering: a correction hides a later fault | Only named items are settled, and left out only while rule, subject and both texts are equal; `adjustment_entry` compares every correction with its batch |
| Seller | Information disclosure: a debt or a correction is read by others | `wallet.view` and `wallet.adjust`; the seller reads his own lines |

## Rollout and rollback

One release with the whole step, after `seller-money-contract`. Order of the merges: 1, 8, 2, then this one. So it stands on `seller-money-in-admin-app`, whose texts the new refusal rows need, and on `payout-states`, whose call of `AfterEntries` the source test wants. M7 `cash-debts` replaces the same requirement of `money-reconciliation`: who comes second copies the block from `main` again and adds only its own part. The first night after the release may show items of the three new rules; they are faults of before, and the runbook says what to do. There is no production and no real data. A fault is fixed forward.
