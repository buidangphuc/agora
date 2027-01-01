## Context

Numbers, lines and rules were read at `3b676138f` and checked again at `63a3d75f5` on 2027-01-01. `P` = `contexts/payment/payment/internal`, `MIG` = `contexts/payment/migrations/payment`, `N` = `contexts/messaging/notification/internal`, `V` = `packages/web/contract/src/views`, `S` = `apps/seller/src`, `A` = `apps/admin/src`, `G` = `edge/gateway/internal/edge`.

This file holds what more than one change of step M8 needs: the changes and their owners, the contract, the states, the tables, the locks, the codes and all words. The other designs point here and do not repeat it. Where this file and another design differ, this file is right.

What the code does today and the step builds on:

- A payout takes its money from the wallet at the request (`P/store/payout_tx.go:69`). `ResolvePayoutTx` ends it from PENDING in one click; nothing writes PROCESSING.
- The way back exists and is idempotent: batch `payout:<id>:back` (`P/books/batches.go:124`), written once by `books.Write`.
- "Covered" is `Withdrawal.Short()` over `queryFunds` (`P/store/holdback.go:22`). M8 calls it and never edits it; the hold of M7 reaches payouts through it.
- Every batch with an entry of a seller is written under `lockSeller` (`P/store/ledger.go:158`), and one transaction touches one seller.
- `order` ignores unknown types on `payment.events` (`contexts/ordering/order/internal/events/payment.go:88`), so three new types do it no harm.

## The changes of the step

| # | Change | Lane | Needs |
|---|---|---|---|
| 1 | `seller-money-contract` | contract, words, base of `payment` | - |
| 2 | `payout-states` | `payment`: the states of a payout, its way back, the erased account, the rule `payout_entry` | 1 |
| 3 | `wallet-corrections` | `payment`: corrections, debts, the event of a released order, the nightly rules for both, the runbook | 1 |
| 4 | `order-statement-and-loose-money` | `payment`: `GetOrderStatement`, the event of money that fits no order | 1 |
| 5 | `seller-money-access` | `gateway`, README of `identity` | 1 |
| 6 | `notices-of-seller-money` | `notification`, topic and broker files | 1 |
| 7 | `seller-money-in-seller-app` | seller app | 1 |
| 8 | `seller-money-in-admin-app` | admin app | 1 |
| 9 | `seller-money-e2e-and-removals` | e2e, the older RPC and fields, plan, ADR | 2 to 8 merged |

Change 1 is built in three packages: the contract (section 1 of its tasks), then the words (section 2) and the base of `payment` (section 3) side by side. 5 and 6 can start after the first, 7 and 8 after the words, 2, 3 and 4 after the base.

2 to 8 are built side by side. 2, 3 and 4 are one Go module; they share only the files named below the table, because 1 has put the kinds, the columns, the debt rule, the events and the constructors in place. 7 and 8 are tested against the contract.

**Order of the merges:** 1, 8, 2, 3. 4, 5, 6 and 7 at any time after 1. 9 last. The admin app has a test that wants a text for each admin row of `refusal-reasons.json`, so 2 and 3 are green in `apps/admin` only on top of 8. The source test of 3 wants the call of `AfterEntries` that 2 writes. The branch of every other change is green alone.

Each lane edits only its files:

| Lane | Owns | Also changed by M7 or M6 (take the union) |
|---|---|---|
| 1 | `contracts/platform/{payment,notification,audit}/v1`, `contracts/testdata/{staff-permissions,audit-catalogue}.json`, `contracts/*_test.go` except those named below, `packages/go/pkg/{staffperm,auditx}`, `V/**`, `MIG/0012*`, `P/books/**`, `P/store/{ledger,ledger_lines,seller_money,seller_debt}.go` with their twins in `store/fake`, `P/store/fake/books.go`, `P/store/storetest/**`, `P/events/seller_money.go`, `P/reconcile/rules_contract_test.go` (new); the one-line edits of `proposal.md` | M7: `payment.proto`, `notification.proto`, the audit catalogue and its count, `V/labels/**`, `V/notifications.ts`, `P/store/ledger.go` (funds query only), `MIG` number. M6: `notification.proto`, `V/**` |
| 2 | `P/store/{payout_tx,wallet,obligations,reconcile}.go`, `P/store/fake/{payout_tx,wallet}.go`, `P/payment/{payout,payout_queue}.go`, `P/rpc/{payout,payout_resolve,payout_queue,payout_errors}.go`, `P/events/user_erasure.go`, `P/rpc/finance_rights_test.go`, `P/reconcile/payout_test.go` (new), `MIG/0013*`, the rows `PAYOUT_*` of `refusal-reasons.json` | M7: `P/store/reconcile.go` (`undosOf`) beside `PayoutErrors`, and its new `P/store/cash_debt_pg_test.go`. M6: its new `P/settlement/kept_compensation_test.go`. See "New tests of M6 and M7" |
| 3 | new `P/store/{adjustment,debts,reconcile_wallet}.go` with twins, `P/store/{undo,released_order}.go`, `P/store/fake/{undo,released_order}.go`, new `P/payment/adjustment.go`, `P/payment/service.go`, new `P/rpc/{adjustment,adjustment_errors,debts,reconciliation_items}.go`, `P/rpc/wallet_ledger.go`, `P/payment/wallet_ledger.go`, `P/reconcile/money.go`, `P/app/app.go`, the rows `ADJUSTMENT_*`, `auditNamesWithoutAWriter` in `contracts/audit_catalogue_contract_test.go`, `docs/runbooks/{reconciliation,alerts}.md` | M7: `wallet_ledger.go` (field 4 of the balance), `money.go`, `app.go`, `alerts.md`, and the requirement named below |
| 4 | new `P/store/order_statement.go`, `P/store/{settlement,receipt,provider_refund,undo_progress}.go`, `P/store/fake/{settlement,attempts}.go`, `P/payment/settlement.go`, new `P/rpc/order_statement.go` | M7: none |
| 5 | `edge/gateway/**`, `contexts/identity/identity/README.md` | M7: `policy.go`, `policy_test.go` (`CloseDisputeHold`), `rpc_classification_test.go`. M6: `order.go` |
| 6 | `contexts/messaging/**`, `contracts/event_types_contract_test.go`, `infra/compose/topics.txt`, `infra/gitops/platform/infra/redpanda.yaml`, `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` with its entry in `infra/gitops/FEATURES.yaml`, `tools/asdlc/tests/test_compose_go_services.py`, `docs/architecture/**`, `docs/adr/0009*` | M7 and M6: `N/events/{undo_notices,audience_test}.go`, `N/store/notice_code_pg_test.go`, README |
| 7 | `apps/seller/**` | M7: `app/seller/wallet/page.tsx` (one line under the held amount). M6: the return card and `app/seller/orders/[id]/page.tsx` |
| 8 | `apps/admin/**`, the cash hold of M7 on `/admin/wallets` included | M7: dispute pages, `domain/areas.ts`. M6: `features/orders/OrderDetailView.tsx`, which M8 leaves alone |
| 9 | `e2e/**`, `tools/seed/**`, every deletion, `contracts/fixed_sets_contract_test.go`, `plans/money-flows/**`, `docs/adr/0029*`, `docs/legal/**` | M6 and M7: `plan.md`, e2e steps |

Files that several lanes write, each only its own block:

| File | Block |
|---|---|
| `README.md`, `FEATURES.yaml` of `payment` | 2, 3 and 4, one each |
| `contracts/testdata/refusal-reasons.json` | 2 `PAYOUT_*`, 3 `ADJUSTMENT_*` |
| `P/rpcerr/rpcerr.go` | 2 the `PAYOUT_*` lines in the present block, 3 a `const` block of its own at the end of the file |
| `P/reconcile/money_test.go` | 2 the helper `payout` only, 3 the rest |
| `P/rpc/refusal_reasons_test.go`, `P/rpc/error_table_test.go` | 2 and 3, one case for each reason of their own |
| `P/store/schema_pg_test.go` | 1, then 2 with the tests of `0013` at the end |
| `contracts/FEATURES.yaml` | each change at the end |

No lane touches `units.yaml`: an input of `notification` from `payment` would need an entry in `BORROWED` of `pipeline.py`. The golden files are read without an input, as those of `order` are today. Nobody touches `tools/devenv/{pipeline,deploy,release_e2e}.py` or `.gitea/workflows/ci.yaml`. New page work stands in new component files; a `page.tsx` gets one line.

### New tests of M6 and M7

They merge without a text conflict and can fail afterwards. Lanes 2 and 3 have a merge task for them, and whoever merges second does it:

- `TestAPendingPayoutMustCoverTheCashDebt` (M7, `P/store/cash_debt_pg_test.go`) moves to the step APPROVED and to `can_approve`.
- A direct call of `NewPgAttemptStore`, `NewPostgresSettlementLedger` or `NewPostgresWalletRepository` gets the argument `money`. A test that goes through `storetest.PostgresLedger` or the rigs needs no change.
- `TestAnErasedSellerKeepsHisCashDebt` (M7) calls `EraseAccount` where it called `EraseSellerPayouts`.
- 14 is the number of `TestOneUndoStaysWithinItsStatements` on `main` before this step. Change 3 raises it by the statements of `AfterEntries`; M7 adds none to it.

### Who changes which main requirement

A requirement is changed by one change only, or the archive of the second would undo the first.

| Requirement | Change |
|---|---|
| `balanced-ledger` all three; `monetization-contract` "Fee and commission ledger types"; `undo-words` "The word follows the fact" | 1 |
| `seller-payout-holdback` "An administrator or service resolves a pending payout", "A payout is completed only while the seller's money covers it", "An administrator lists the payouts of one status", "Money of a banned seller stays until a person decides", "A fee after a payout request does not block the payout"; `payment-user-erasure`; `payment-payout-obligations` "A resolved payout stops counting as pending" | 2 |
| `money-reconciliation` "The money of an order is compared undo by undo", with the text for `payout_entry` of this file | 3. M7 `cash-debts` replaces the same requirement with its rule `cash_debt`: who merges or archives second copies the block from `main` again and adds only its own rows, sentences and scenarios |
| `edge-route-policy` "The payout queue is routed …", "The edge asks for the finance permissions"; `finance-staff-access` "Money is read and decided by permission", with the rights of this file | 5 |
| `notification-service-runtime` "Kafka consumers run on the SDK loop …"; `deploy-runtime` topics; `money-notices` "A notice about money cannot be switched off" | 6 |
| `ui-seller` "The seller order page shows the settlement breakdown", "The wallet ledger shows Vietnamese type labels", "The wallet shows the payout history" | 7 |
| `admin-payout-queue-ui`, `admin-finance-lookup-ui`, `admin-area-navigation` "Finance has its own pages and rights"; `checkout-xu-ui` "The payout queue shows the income from xu" (both payouts can be approved; the numbers stand in the list PENDING) | 8 |
| what names `GetOrderSettlement`: `monetization-contract` "Order settlement lookup RPC", `seller-commission`, `xu-settlement`, `xu-refunds`, `undo-contract` | 9 |

`notification-contract`, `money-notices` "Each stage tells …" and `seller-payout-holdback` "The wallet shows what can be paid out" stay as they are: M6 and M7 change them, and M8 adds requirements of its own beside them.

## `payment.proto`

In messages and enums that exist M8 starts at 20. New ones start at 1.

```proto
enum PayoutStatus {            // existing
  PAYOUT_STATUS_FAILED = 20;   // the transfer did not arrive; the money went back once
}
enum PayoutOutcome {           // existing
  PAYOUT_OUTCOME_APPROVED = 20;
  PAYOUT_OUTCOME_FAILED = 21;
}
enum WalletTransactionType {   // existing
  WALLET_TRANSACTION_TYPE_ADJUSTMENT = 20;        // Agora corrects a wrong booking
  WALLET_TRANSACTION_TYPE_DEBT_REPAID = 21;       // the seller paid a debt by bank transfer
  WALLET_TRANSACTION_TYPE_DEBT_WRITTEN_OFF = 22;  // Agora gave up a debt
}
enum WalletEntryStatus {       // existing
  WALLET_ENTRY_STATUS_FAILED = 20; // both lines of a payout whose transfer failed
}

enum PayoutFailure {
  PAYOUT_FAILURE_UNSPECIFIED = 0;
  PAYOUT_FAILURE_ACCOUNT_NOT_FOUND = 1;
  PAYOUT_FAILURE_ACCOUNT_CLOSED = 2;
  PAYOUT_FAILURE_NAME_MISMATCH = 3;
  PAYOUT_FAILURE_BANK_REFUSED = 4;
  PAYOUT_FAILURE_NOT_SENT = 5;         // approved, and stopped by staff before the transfer
  PAYOUT_FAILURE_RETURNED_BY_BANK = 6; // after COMPLETED, and only then
}
enum PayoutRejectReason {
  PAYOUT_REJECT_REASON_UNSPECIFIED = 0;
  PAYOUT_REJECT_REASON_WRONG_ACCOUNT = 1;
  PAYOUT_REJECT_REASON_NOT_COVERED = 2;
  PAYOUT_REJECT_REASON_UNDER_REVIEW = 3;
  PAYOUT_REJECT_REASON_ON_REQUEST = 4;
  PAYOUT_REJECT_REASON_OTHER = 5;
}

message PayoutRequest {        // existing
  string transfer_code = 20;   // made by payment at the approval, the content of the bank transfer; empty before it and for a rejected payout; for the seller and staff with payout.view
  PayoutFailure failure = 21;
  PayoutRejectReason reject_reason = 22;
  google.protobuf.Timestamp approved_at = 23;
  google.protobuf.Timestamp paid_at = 24;   // stays when the bank returns the money later
  bool account_erased = 25;    // the owner is erased: account number and name are empty
  bool unclaimed = 26;         // the money went back to Agora, because its owner is erased
}
message ResolvePayoutRequest { // existing; reason is no longer read and goes with the removals
  PayoutFailure failure = 21;  // required for FAILED; COMPLETED needs no fact, the payout has its code
  PayoutRejectReason reject_reason = 22; // required for REJECTED
}
message ListPayoutsRequest {   // existing; exactly one of status, transfer_code and unclaimed
  string transfer_code = 20;   // the payout with this code, in any status
  bool unclaimed = 21;
}
message PayoutQueueRow {       // existing
  bool can_approve = 20;       // PENDING, covered, and the account is not erased; can_complete goes with the removals
  bool money_short = 21;       // PROCESSING, and the balance no longer covers the held money: a refund or a ruling came after the approval
}

message WalletEntry {          // existing
  string batch_id = 20;
  string order_id = 21;        // empty for a payout, a fee, a repayment and a write-off
  int64 batch_amount = 22;     // what the whole batch moved in this wallet, with its sign; a correction of the line opens with it
}
message WalletDebt {
  SellerDebtCause cause = 1;
  string order_id = 2;         // may be empty
  google.protobuf.Timestamp opened_at = 3;
}
message GetWalletBalanceResponse { // existing; M7 has field 4
  WalletDebt debt = 20;        // set while the balance is below 0; the amount is the balance
}

enum SellerDebtCause {
  SELLER_DEBT_CAUSE_UNSPECIFIED = 0;
  SELLER_DEBT_CAUSE_REFUND = 1;      // an undo of an order
  SELLER_DEBT_CAUSE_CORRECTION = 2;  // an adjustment
}
message SellerDebt {
  string id = 1;
  string seller_id = 2;
  int64 amount = 3;            // now, from the ledger, above 0
  int64 peak_amount = 4;
  SellerDebtCause cause = 5;
  string order_id = 6;
  google.protobuf.Timestamp opened_at = 7;
  int64 open_payouts = 8;      // money of payouts in PENDING and PROCESSING, already taken from the wallet
}
message ListSellerDebtsRequest { platform.common.v1.PageRequest page = 1; }
message ListSellerDebtsResponse { repeated SellerDebt debts = 1; platform.common.v1.PageResponse page = 2; }

enum AdjustmentReason {
  ADJUSTMENT_REASON_UNSPECIFIED = 0;
  ADJUSTMENT_REASON_WRONG_BOOKING = 1;
  ADJUSTMENT_REASON_DEBT_REPAID = 2;
  ADJUSTMENT_REASON_DEBT_WRITTEN_OFF = 3;
}
enum ReconciliationRule {      // the nightly rules that a wallet can be corrected for; the stored word is the name in small letters
  RECONCILIATION_RULE_UNSPECIFIED = 0;
  RECONCILIATION_RULE_SETTLEMENT_ENTRY = 1;
  RECONCILIATION_RULE_COD_SHARE = 2;
  RECONCILIATION_RULE_UNDO_BATCH = 3;
  RECONCILIATION_RULE_ORDER_ZERO = 4;
  RECONCILIATION_RULE_PAYOUT_ENTRY = 5;
}
message ReconciliationItem { ReconciliationRule rule = 1; string subject_id = 2; }
message Adjustment {
  string id = 1;
  string seller_id = 2;
  string order_id = 3;
  int64 amount = 4;            // above 0 into the wallet, below 0 out of it
  AdjustmentReason reason = 5;
  string corrects_batch_id = 6;
  ReconciliationItem item = 7;
  google.protobuf.Timestamp created_at = 8;
}
message CreateAdjustmentRequest {
  string seller_id = 1;
  int64 amount = 2;            // not 0; above 0 for DEBT_REPAID and DEBT_WRITTEN_OFF
  AdjustmentReason reason = 3;
  string idempotency_key = 4;  // 1 to 64 characters of [A-Za-z0-9._:-]
  oneof target {               // required for WRONG_BOOKING, refused for the other two
    string corrects_batch_id = 5;
    ReconciliationItem item = 6;
  }
  optional int64 expected_balance = 7; // required for every reason, 0 included: the wallet balance that the page showed. Another balance is ADJUSTMENT_BALANCE_CHANGED
  repeated ReconciliationItem also_settles = 8; // WRONG_BOOKING only, at most 20, none twice and not the target: other items of the same order that this correction repairs too; SETTLEMENT_ENTRY, COD_SHARE or UNDO_BATCH
}
message CreateAdjustmentResponse {
  Adjustment adjustment = 1;
  bool already_booked = 2;
  repeated ReconciliationItem settled_items = 3; // what the nightly comparison will no longer report, also with already_booked; never ORDER_ZERO, which is judged by the amount
}
message ListAdjustmentsRequest { string seller_id = 1; platform.common.v1.PageRequest page = 2; } // seller_id may be empty
message ListAdjustmentsResponse { repeated Adjustment adjustments = 1; platform.common.v1.PageResponse page = 2; }

message OpenReconciliationItem {  // of the five rules; unresolved, seen by two runs, not settled by a correction
  ReconciliationItem item = 1;
  string seller_id = 2;        // empty while the item has no amount yet
  string order_id = 3;         // empty for PAYOUT_ENTRY
  int64 proposed_amount = 4;   // what the wallet of this seller lacks, below 0 what it has too much; 0: the wallet is right and the fault is in the accounts of Agora
  bool booking_missing = 5;    // its event would still write it: send the event again, do not correct
  bool compare_again = 6;      // a correction of this order came after the last comparison, or the amount is missing or of an older text: run the comparison first
  google.protobuf.Timestamp first_seen = 7;
  bool account_erased = 8;     // the account of this seller is erased: an amount above 0 is refused with ADJUSTMENT_SELLER_ERASED
  bool other_item_first = 9;   // ORDER_ZERO only: another item of this order is open, correct that one first
}
message ListReconciliationItemsRequest { string seller_id = 1; string order_id = 2; platform.common.v1.PageRequest page = 3; } // both may be empty
message ListReconciliationItemsResponse { repeated OpenReconciliationItem items = 1; platform.common.v1.PageResponse page = 2; }

message GetOrderStatementRequest { string order_id = 1; }
message GetOrderStatementResponse {       // of one seller
  string order_id = 1;
  string seller_id = 2;
  repeated WalletEntry entries = 3;       // every wallet line that this seller has of the order, oldest first
  repeated StatementTotal totals = 4;     // one per type that occurs, in the order of the first line
  int64 net = 5;                          // the sum of entries, and of totals
  int32 commission_rate_bps = 6;
  int64 xu_credited = 7;                  // the part of the sale that the buyer paid with xu
  google.protobuf.Timestamp released_at = 8; // unset while the money of the order is held: it can still be returned or is disputed
  StatementCash cash = 9;                 // set for a completed cash order of this seller
  repeated string other_seller_ids = 10;  // for staff only: sellers who have batches of this order too
}
message StatementTotal { WalletTransactionType type = 1; int64 amount = 2; }
message StatementCash {
  int64 received = 1;    // in the hand of the seller; never in the wallet and never in net
  int64 given_back = 2;  // cash of undos that is known to be done
}

rpc CreateAdjustment(CreateAdjustmentRequest) returns (CreateAdjustmentResponse);
rpc ListAdjustments(ListAdjustmentsRequest) returns (ListAdjustmentsResponse);
rpc ListReconciliationItems(ListReconciliationItemsRequest) returns (ListReconciliationItemsResponse);
rpc ListSellerDebts(ListSellerDebtsRequest) returns (ListSellerDebtsResponse);
rpc GetOrderStatement(GetOrderStatementRequest) returns (GetOrderStatementResponse);
```

```proto
// Topic payment.events, key seller_id, event id "payout-changed:<payout_id>:<version>". Not written for an erased seller.
message PayoutChanged {
  string payout_id = 1;
  string seller_id = 2;
  int64 amount = 3;
  PayoutStatus status = 4;
  PayoutFailure failure = 5;
  PayoutRejectReason reject_reason = 6;
  int32 version = 7;
  google.protobuf.Timestamp changed_at = 8;
}
enum SellerBalanceChange {
  SELLER_BALANCE_CHANGE_UNSPECIFIED = 0;
  SELLER_BALANCE_CHANGE_ORDER_RELEASED = 1;
  SELLER_BALANCE_CHANGE_DEBT_OPENED = 2;
  SELLER_BALANCE_CHANGE_DEBT_CLOSED = 3;
  SELLER_BALANCE_CHANGE_CORRECTED = 4;
}
// Only facts that the seller is told; not every entry of the ledger. Each happens once, so there is no version.
// Topic payment.events, key seller_id, event id "seller-balance:<change>:<id>".
message SellerBalanceChanged {
  string id = 1;              // the order, the debt or the adjustment
  string seller_id = 2;
  SellerBalanceChange change = 3;
  int64 amount = 4;           // released; the debt at its opening; the peak at its end; the correction with its sign
  string order_id = 5;        // may be empty
  SellerDebtCause debt_cause = 6;
  AdjustmentReason adjustment_reason = 7; // also when a correction opened or closed the debt
  google.protobuf.Timestamp changed_at = 8;
}
// Topic payment.events, key id, event id "unmatched-money:<id>:<version>".
message UnmatchedMoneyChanged {
  string id = 1;
  string buyer_id = 2;
  string order_id = 3;        // empty when the payment was for several orders
  int64 amount = 4;
  UnmatchedMoneyReason reason = 5;
  UndoTransferState state = 6; // ON_THE_WAY, STUCK, PAID or PAID_BY_HAND
  PaymentMethod payment_method = 7;
  int32 version = 8;          // from 1, one more with every change of state
  google.protobuf.Timestamp changed_at = 9;
}
```

The comments of the RPCs name who may call them, the refusals and what a repeat does, as the tables below say. The comment of `ResolvePayout` loses `payment:write`.

**Ids of people.** "No raw user id in events" means: one reader in one named field and nobody else. `notification` must know whom to tell, and a synchronous call for it would break ADR-0029. Logs name people by fingerprint only.

## The states of a payout

`ResolvePayout` is for staff with `payout.decide`. The path for a service with `payment:write` goes: no service calls it, and an approval and a transfer are acts of a person. Such a service keeps `ChargeSellerFee`.

**Nobody decides his own payout.** When the seller of the payout is the caller, every outcome is `PERMISSION_DENIED`. The seller of a payout never changes, so it is read once, before the audit. Otherwise a member with both roles could record a return that never happened and get the money a second time, which `CreateAdjustment` refuses him. So the event needs no mark that the actor is the seller.

| From | Outcome | Guard, in this order | To | Batch | Written | Event |
|---|---|---|---|---|---|---|
| – | `RequestPayout` | as today: own wallet, KYC, not banned, withdrawable; new: the account is not erased, `PERMISSION_DENIED` without a reason | PENDING | `payout:<id>`: SELLER -, BANK + | row, version 1 | none; the seller clicked |
| PENDING | APPROVED | account not erased; not banned, or `release_banned`; `Short()` is false | PROCESSING | – | `approved_by`, `approved_at`, `transfer_code` | `PayoutChanged` |
| PENDING | REJECTED | `reject_reason`; the batch `payout:<id>` exists | REJECTED | way back | `reject_reason`, `resolved_by`, `resolved_at` | `PayoutChanged` |
| PROCESSING | COMPLETED | none: the money has left | COMPLETED | – | `paid_at`, `resolved_by`, `resolved_at` | `PayoutChanged` |
| PROCESSING | FAILED | a code other than RETURNED_BY_BANK; the batch exists | FAILED | way back | `failure`, `resolved_by`, `resolved_at` | `PayoutChanged` |
| COMPLETED | FAILED | the code RETURNED_BY_BANK; the batch exists | FAILED | way back | the same; `transfer_code` and `paid_at` stay | `PayoutChanged` |

Each step adds 1 to `version` and sets `updated_at`. REJECTED and FAILED are final; a new try is a new request. A payout in PROCESSING cannot be rejected: "rejected" always means that no transfer was started, and FAILED with NOT_SENT stops an approved one.

**Transfer code.** The system gives each approved payout one code: `AGR` and 12 characters of `0123456789ABCDEFGHJKMNPQRSTVWXYZ`, drawn from `crypto/rand`. Letters and digits only, because banks drop other signs from the content of a transfer, and no I, L, O, U. Staff copy it into the transfer and confirm with one button; nobody types a reference, so none can be wrong. The code never changes and stays on a payout that fails. It is unique, also when one bulk file of the bank pays several payouts: each line of the file has its own code. The same code is in the search of staff and, once `paid_at` is set, in the history of the seller.
What is given up, by the owner's word: a second transfer for one payout is no longer noticed by another reference. The second member reads that the payout was already handled, and both transfers carry the same code in the statement of the bank.

A ban, a refund or a ruling of M7 after the approval stops nothing by itself. The row in PROCESSING shows `seller_banned`, `seller_balance` and `money_short`, and the page warns before a transfer when the seller is banned, when his balance is below 0, and when the money that is left does not cover what is held. `money_short` is `Short()` of the same query, so the hold of M7 is in it without a line. Staff end the payout with NOT_SENT if they have not sent the money. Otherwise it is completed; after a refund the seller can then be in debt, after a ruling the hold takes what is left and what comes later.

**Way back.** One key, `payout:<id>:back`. The owner decides the lines, read from `erased_accounts` under the seller lock:

| Owner | Kind | Lines | Row |
|---|---|---|---|
| exists | `payout_back` | SELLER +, BANK - | – |
| erased | `payout_unclaimed` | ADJUSTMENT +, BANK - | `unclaimed` = true |

`payout_unclaimed` has no line in the wallet, or the lines of the erased seller would no longer add up to his balance. The status is checked before the batch is built, so a repeat after an erasure never builds other content for the same key. Payouts with `unclaimed` are the staff queue "Tiền trả về không có chủ". They stay there: the money stands in ADJUSTMENT until the owner of the marketplace has decided what happens to it (settled Q2).

**Repeats and wrong order.**

| Call \ status | PENDING | PROCESSING | COMPLETED | REJECTED | FAILED |
|---|---|---|---|---|---|
| APPROVED | does it | repeat | changed | changed | changed |
| REJECTED | does it | changed | changed | repeat | changed |
| COMPLETED | changed | does it | repeat | changed | failed with code 1 to 5: `PAYOUT_MONEY_IS_BACK`; returned by the bank: changed |
| FAILED, code 1 to 5 | changed | does it | changed | changed | repeat |
| FAILED, RETURNED_BY_BANK | changed | changed | does it | changed | repeat |

"repeat" answers `already_resolved` = true, writes nothing and keeps the first facts. "changed" is `PAYOUT_STATE_CHANGED`: the page reads the list again.

`PAYOUT_MONEY_IS_BACK` is no stale page: a person says that he made the transfer, and the money also stands in the wallet again, or with Agora when the payout is unclaimed. The text names both, because the answer does not say which. The dialog stays open with the code. The runbook: look for the code in the statement of the bank; if the transfer was made, correct the batch `payout:<id>:back` by minus the amount. The correction names this batch and the payout keeps its code, so the fact needs no text. When the payout is unclaimed, no money went to a wallet and nothing is corrected; the payout stays in the list of unclaimed money with this fact in the ticket.

**Account number.** Staff with `payout.view` get it in full for PENDING and PROCESSING, because the transfer is made in PROCESSING, and masked to the last 4 characters for the other three. The rule holds for `ListPayouts`, the answer of `ResolvePayout` and `ListPayoutHistory` read by staff. The table of the page masks it in every tab; the full number stands only in the dialogs. The seller reads his own.

**Erased account** (payment finding 2). `UserErased` in one transaction under the seller lock: insert `erased_accounts`, empty `account_number` and `account_name` of his payouts. A correction has no text about a person. `account_erased` is "the seller stands in `erased_accounts`". The text "Đã xóa" leaves the service; the apps write it.

## Corrections

`CreateAdjustment` writes one row and one batch `adjustment:<id>`, whose reference is the id of the adjustment.

| Reason | Kind | Lines | Target | Other conditions |
|---|---|---|---|---|
| WRONG_BOOKING | `adjustment` | SELLER ±, ADJUSTMENT ∓ | a batch or an item, exactly one, and `also_settles` | may take the balance below 0 and then opens a debt; above 0 not for an erased seller |
| DEBT_REPAID | `repayment` | SELLER +, BANK - | none; the server stores the open debt when there is one | any amount above 0, with or without a debt; for an erased seller at most the debt |
| DEBT_WRITTEN_OFF | `write_off` | SELLER +, ADJUSTMENT - | the open debt | at most the debt; no payout of this seller in PENDING or PROCESSING |

- **A batch** must exist, have an entry of SELLER and name this seller.
- **No note.** Reason, target, amount and audit entry say what was done; a typed text could hold an account number (owner, 2027-01-01).
- **The form opens filled in.** From an item with the seller, the order and `proposed_amount` of `ListReconciliationItems`; from a line of the wallet with minus `batch_amount`, which takes the whole batch back. A repayment and a write-off open with the debt. Staff may change the amount and type nothing else, no bank reference either (owner, 2027-01-01).
- **The balance that staff saw.** `expected_balance` is the balance that the page showed when the form opened, for all three reasons. Under the seller lock, after the answer to a repeated key and before anything is written, `payment` compares it with the sum of the SELLER entries. Another balance is `ADJUSTMENT_BALANCE_CHANGED`. So of two members who book the same transfer side by side one is refused, and so is a second form that was opened before the first was sent. The more exact refusals of a target, of money for an erased seller by a wrong booking, and of an open payout come first. A sale or a refund in the meantime changes the balance too, and then staff confirm once more.
- **What the balance does not stop.** After the refusal the form reads the balance again and shows the latest corrections of the seller above the button. A person who confirms then, or who opens the form only after the first booking, can still book the same transfer a second time. No system of Agora knows the transfer, and the list of corrections is the only sign of it.
- **More than the debt.** What a seller pays above his debt, or after sales already covered it, goes into his wallet. An erased seller has no wallet to pay out from, so for him a repayment above the debt is `ADJUSTMENT_SELLER_ERASED`, and staff send the rest back.
- **An item** must be unresolved and confirmed by two runs (`last_seen >= first_seen + ConfirmAfter`, as `Open` of `reconcile`). Its order, the part of the subject before `/`, or its payout must belong to this seller by a batch, a row in `cod_sales` or `released_orders`, or an undo.
- **Each thing is corrected once.** A batch explains one item: the sale its SETTLEMENT_ENTRY or COD_SHARE, a batch of an undo its UNDO_BATCH, a batch of a payout its PAYOUT_ENTRY. A batch is refused when a correction of this seller names it or has stored the item that it explains. An item is refused when a correction of this seller has stored it with its present two texts. An item is also refused as a target while a correction of this seller on its order or payout is newer than the last comparison, because its amount may be repaired already. All are `ADJUSTMENT_ALREADY_MADE`. To change a correction, staff name its batch `adjustment:<id>`, which again works once.
- **ORDER_ZERO comes last.** It is judged by the amount and never stored. A fault of a sale or an undo shows there a second time, so it is refused with `ADJUSTMENT_OTHER_ITEM_OPEN` while an item of SETTLEMENT_ENTRY, COD_SHARE or UNDO_BATCH of the same order is open, unless that one is known to lack 0. The list says so with `other_item_first`.
- **A missing booking is repaired by sending its event again.** `ADJUSTMENT_BOOKING_MISSING` when the event would still write: SETTLEMENT_ENTRY without the batch `sale:<order>`, COD_SHARE without the row in `cod_sales`, UNDO_BATCH whose undo is not BOOKED. A batch that is missing beside a booked undo is a fault that no event repairs, so it is corrected.
- **A write-off waits for the payouts.** While one is PENDING or PROCESSING, the debt exists because its money has left the wallet. Written off, the payout would be covered again or come back as money that the seller can withdraw. `ADJUSTMENT_PAYOUT_OPEN`. When the bank returns a payout after a write-off, the runbook corrects the batch of the write-off.
- **A sale that was booked for the wrong seller** takes two corrections: first the right seller through the item, then the wrong one through the batch `sale:<order>`. After the next run the item is closed and the right seller could not be named by it. "Once" counts for each seller.
- The order of the correction is the one of its target, never typed. So the money is held and released with that order, and a mistyped id cannot hold it for ever. Repayment and write-off have no order.
- **The item closes.** The ledger is append-only, so a wrong batch is found again every night. The correction stores with its two texts in `wallet_adjustment_items`: the item that it names, unless it is ORDER_ZERO, or the unresolved item that its batch explains, and each item of `also_settles`. Nothing else of the order is settled, so a second fault stays visible. The comparison leaves out a difference whose rule, subject and both texts are stored. As soon as one text changes it is reported again. So an order that ends at a wrong amount is reported each night until the amount is right, also when a later correction brings back the texts of an earlier night.
- `also_settles` is for one fault that shows under several rules. Each must be open, confirmed, of the same order, no missing booking and of SETTLEMENT_ENTRY, COD_SHARE or UNDO_BATCH. One that does not fit refuses the whole call. Another rule, an item that is named twice and the item of the target are `INVALID_ARGUMENT`, before the audit.
- **A stored text must not change by a normal step.** The texts of a rule name only what is wrong, never a state that still moves. So `payout_entry` has no status of the payout in its text.
- **A line that is corrected before its item exists.** The next comparison takes the correction off from the amount. When nothing is left, it stores the item as settled for this correction and reports nothing; otherwise it reports the item with the rest. So one fault is never proposed a second time. The rule is in the design of change 3.
- The row has `requested_by` and `approved_by` as fingerprints. `approved_by` stays empty (D6). Nothing reads them yet, and no message has them.
- Nobody corrects his own wallet: `PERMISSION_DENIED`.
- Batch ids and subjects are `[A-Za-z0-9._:/-]`, at most 200 characters each, after trimming. Refund ids, undo ids and UUIDs fit, and a pasted sentence does not. The target is looked up before the audit, so the audit, which is never erased, holds only targets that exist. It is checked again under the lock.
- A repeat with the same key and content (`also_settles` included) answers the first with `already_booked` and the same `settled_items`, before any other check of the books.

## Debts

A debt is the sum of the SELLER entries below 0, the same number as `debt_balance` and "Đang nợ" today. One open row per seller; the amount is never stored, only the peak.

`NextDebt(open, balance, entered, cause, now)` runs once at the end of a transaction that wrote an entry of a seller, never after each batch: an undo that Agora bears writes a minus and then a plus, and a debt between them never existed.

| Open row | Balance | Result | Event |
|---|---|---|---|
| no | 0 or more | nothing | CORRECTED when the transaction is a correction |
| no | below 0 | open: cause, batch and order of the last batch of the transaction that took from the seller; when none took, of the newest stored batch of the seller with a SELLER entry below 0; peak = the debt | DEBT_OPENED |
| yes | below 0 | peak = max(peak, debt) | CORRECTED when the transaction is a correction |
| yes | 0 or more | `closed_at` | DEBT_CLOSED |

- The second cause is for a seller who fell below 0 before the code called `AfterEntries`, in an older replica or between two merges. A sale, a payout that comes back or a correction above 0 then opens the row instead of failing. A balance below 0 always has such a batch, and it is the rule of the INSERT of `0012`.
- A write-off needs an open row, a repayment does not. `OpenDebtRow` opens a missing one below 0 by the same rule, without an event, before the amount is looked at. The one event of the correction follows: DEBT_CLOSED when it closes a debt, also when it pays more than the debt, else CORRECTED.
- The time is `clock_timestamp()`, read by `AfterEntries` after the seller lock. It is never taken from the caller: a time from before the wait could close a debt before it was opened.
- The cause is CORRECTION for the kind `adjustment`, otherwise REFUND. A payout and a plan fee never take more than the balance, so they open none.
- A correction gives exactly one event: the one about the debt when it opened or closed one, with `adjustment_reason`, else CORRECTED.
- A refund while a payout is PENDING opens a debt although the money has not left Agora. That is wanted: one definition everywhere. The approval is then refused as short, the list shows `open_payouts`, and a rejection closes the debt.
- A held sale closes a debt, and its return opens a new row.
- A cash debt of M7 is no entry and opens none.

**Released order.** `ReleaseOrder` writes ORDER_RELEASED when it inserted the row and the SELLER entries of the order that the seller of the release owns sum above 0. When the credit comes after the release, `AfterEntries` writes it, only when this transaction wrote the batch `sale:<order>` for the seller of the release. An undo, a compensation or a correction of a released order writes none. Both use the event id of the order, so there is one. An order with nothing for the seller is silent.

## The statement of an order

For a seller of the order, and for staff with `payment.view`. Everybody else, the buyer included, gets the same NOT_FOUND as for an order that `payment` has nothing about. `order` is not asked.

- **An order can have batches of more than one seller**: a sale that was booked for the wrong one and its two corrections. A statement is always of one seller, and two are never added up.
- A seller reads the order when a row in `ledger_batches`, `cod_sales`, `released_orders` or `payment_undos` names him. Entries, totals, net, commission, xu and cash are built from his rows only.
- Staff who have a row of the order themselves read their own statement first. Otherwise staff read the seller of the cash sale, else of the release, else of the first batch, else of the first undo. `other_seller_ids` names the rest; their lines stand in their wallets.
- `released_at` is a fact of the order and the same for each of them, as the hold asks only for the order (`P/store/ledger.go:184`).
- The entries are the lines of the wallet for these batches, built by the same table (`walletLines`), so the statement and the wallet cannot differ.
- The caller is checked before the lines are built, so a fault in the books tells a stranger nothing.
- A cash order without xu and voucher has no batch: no entries, and `cash`.
- An order without entries and without `cash` (an unpaid cancel) answers an empty list.

## Money that fits no order

| Row of `unmatched_money` | Event |
|---|---|
| UNKNOWN_ATTEMPT | none: nobody knows the payer |
| ORDER_CANCELLED, the oldest one of its transaction | none: the cancel carries it, and `order` tells it with 113, 112, 111 and 117 |
| every other | version 1 with ON_THE_WAY in the transaction that stores it; then each change of state in `SaveRefundTry` and `DecideProviderRefund` |

The oldest is `ORDER BY created_at, id`, the rule of `LateMoney` (`P/store/undo.go:96`). `created_at` becomes `clock_timestamp()`: with the start of the transaction two receipts could change places, and one of them would be told twice and the other never. Both transactions hold the row lock of the payment.
The buyer and the method come from `payment_attempts` through the receipt. The order is the one of the transaction, or of the attempt when it has one item. The version is `provider_refunds.version`; REQUESTED to SENT changes nothing.

## Tables of `payment_db`

`MIG/0012_seller_money.up.sql`, in change 1. It works with the running version.

```sql
CREATE TABLE erased_accounts (
    user_id   TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

ALTER TABLE payout_requests
    ADD COLUMN transfer_code  TEXT NOT NULL DEFAULT '',
    ADD COLUMN failure        TEXT NOT NULL DEFAULT '',
    ADD COLUMN reject_reason  TEXT NOT NULL DEFAULT '',
    ADD COLUMN approved_by    TEXT NOT NULL DEFAULT '',
    ADD COLUMN approved_at    TIMESTAMPTZ,
    ADD COLUMN paid_at        TIMESTAMPTZ,
    ADD COLUMN unclaimed      BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN version        INT NOT NULL DEFAULT 1,
    ADD COLUMN updated_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp();
CREATE UNIQUE INDEX payout_requests_transfer_code_uidx ON payout_requests (transfer_code) WHERE transfer_code <> '';
CREATE INDEX payout_requests_unclaimed_idx ON payout_requests (created_at, id) WHERE unclaimed;
CREATE INDEX payout_requests_updated_idx ON payout_requests (updated_at);

ALTER TABLE ledger_batches
    DROP CONSTRAINT ledger_batches_kind_check,
    DROP CONSTRAINT ledger_batches_order_check,
    ADD CONSTRAINT ledger_batches_kind_check CHECK (kind IN ('sale', 'cod_sale', 'undo', 'cod_undo', 'compensation', 'compensation_cash',
        'compensation_back', 'payout', 'payout_back', 'payout_unclaimed', 'fee', 'adjustment', 'repayment', 'write_off')),
    ADD CONSTRAINT ledger_batches_order_check CHECK (kind = 'adjustment' OR
        (order_id = '') = (kind IN ('payout', 'payout_back', 'payout_unclaimed', 'fee', 'repayment', 'write_off')));
ALTER TABLE ledger_entries
    DROP CONSTRAINT ledger_entries_account_check,
    ADD CONSTRAINT ledger_entries_account_check CHECK (account IN ('seller', 'buyer_money', 'bank', 'commission', 'xu_cost',
        'voucher_cost', 'fee', 'compensation', 'adjustment'));

CREATE TABLE seller_debts (
    id             TEXT PRIMARY KEY,
    seller_id      TEXT NOT NULL CHECK (seller_id <> ''),
    cause          TEXT NOT NULL CHECK (cause IN ('refund', 'correction')),
    cause_batch_id TEXT NOT NULL REFERENCES ledger_batches (batch_id),
    order_id       TEXT NOT NULL DEFAULT '',
    peak_amount    BIGINT NOT NULL CHECK (peak_amount > 0),
    opened_at      TIMESTAMPTZ NOT NULL,
    closed_at      TIMESTAMPTZ CHECK (closed_at >= opened_at)
);
CREATE UNIQUE INDEX seller_debts_open_uidx ON seller_debts (seller_id) WHERE closed_at IS NULL;
CREATE INDEX seller_debts_age_idx ON seller_debts (opened_at, id) WHERE closed_at IS NULL;

CREATE TABLE wallet_adjustments (
    id                  TEXT PRIMARY KEY,
    idempotency_key     TEXT NOT NULL UNIQUE,
    seller_id           TEXT NOT NULL CHECK (seller_id <> ''),
    order_id            TEXT NOT NULL DEFAULT '',
    amount              BIGINT NOT NULL CHECK (amount <> 0),
    reason              TEXT NOT NULL CHECK (reason IN ('wrong_booking', 'debt_repaid', 'debt_written_off')),
    corrects_batch_id   TEXT REFERENCES ledger_batches (batch_id),
    reconciliation_rule TEXT,
    reconciliation_subject TEXT,
    debt_id             TEXT REFERENCES seller_debts (id),
    requested_by        TEXT NOT NULL CHECK (requested_by <> ''),
    approved_by         TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT wallet_adjustments_target_check CHECK (
        num_nonnulls(corrects_batch_id, reconciliation_rule) = CASE WHEN reason = 'wrong_booking' THEN 1 ELSE 0 END
        AND (reconciliation_rule IS NULL) = (reconciliation_subject IS NULL)),
    CONSTRAINT wallet_adjustments_debt_check CHECK (
        CASE reason WHEN 'wrong_booking' THEN debt_id IS NULL WHEN 'debt_written_off' THEN debt_id IS NOT NULL ELSE true END
        AND (reason = 'wrong_booking' OR (amount > 0 AND order_id = ''))),
    CONSTRAINT wallet_adjustments_second_person_check CHECK (approved_by <> requested_by)
);
CREATE UNIQUE INDEX wallet_adjustments_batch_uidx ON wallet_adjustments (corrects_batch_id) WHERE corrects_batch_id IS NOT NULL;
CREATE INDEX wallet_adjustments_created_idx ON wallet_adjustments (created_at DESC, id DESC);
CREATE INDEX wallet_adjustments_seller_idx ON wallet_adjustments (seller_id, created_at DESC, id DESC);

CREATE TABLE wallet_adjustment_items (
    adjustment_id TEXT NOT NULL REFERENCES wallet_adjustments (id),
    rule          TEXT NOT NULL,
    subject_id    TEXT NOT NULL,
    ours          TEXT NOT NULL,
    theirs        TEXT NOT NULL,
    PRIMARY KEY (adjustment_id, rule, subject_id)
);
CREATE INDEX wallet_adjustment_items_subject_idx ON wallet_adjustment_items (rule, subject_id);

CREATE TABLE reconciliation_amounts (
    rule        TEXT NOT NULL,
    subject_id  TEXT NOT NULL,
    ours        TEXT NOT NULL,
    theirs      TEXT NOT NULL,
    seller_id   TEXT NOT NULL,
    order_id    TEXT NOT NULL DEFAULT '',
    amount      BIGINT NOT NULL,
    compared_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (rule, subject_id)
);

ALTER TABLE provider_refunds ADD COLUMN version INT NOT NULL DEFAULT 1;

INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, order_id, peak_amount, opened_at)
SELECT gen_random_uuid()::text, s.owner_id, 'refund', c.batch_id, c.order_id, -s.net, c.created_at
FROM (SELECT owner_id, SUM(amount)::bigint AS net FROM ledger_entries WHERE account = 'seller' GROUP BY owner_id HAVING SUM(amount) < 0) s
CROSS JOIN LATERAL (SELECT b.batch_id, b.order_id, b.created_at FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
    WHERE e.account = 'seller' AND e.owner_id = s.owner_id AND e.amount < 0 ORDER BY b.created_at DESC, b.batch_id DESC LIMIT 1) c;
```

A repayment without an open debt has no `debt_id`. The expected balance is compared and not stored. `reconciliation_amounts` is written by the nightly run of change 3: the items themselves hold only two texts, and the package that stores them is shared with `order`.

The down file drops them in reverse order and puts the two old lists of `0007` back.

`MIG/0013_payout_states.up.sql`, in change 2, together with the code that obeys it:

```sql
INSERT INTO erased_accounts (user_id) SELECT DISTINCT seller_id FROM payout_requests WHERE account_number = 'Đã xóa' AND account_name = 'Đã xóa' ON CONFLICT DO NOTHING;
UPDATE payout_requests SET account_number = '', account_name = '' WHERE seller_id IN (SELECT user_id FROM erased_accounts);
UPDATE payout_requests SET transfer_code = 'AGR' || upper(left(replace(gen_random_uuid()::text, '-', ''), 12)),
    approved_at = COALESCE(resolved_at, created_at), paid_at = COALESCE(resolved_at, created_at) WHERE status = 3 AND transfer_code = '';
UPDATE payout_requests SET reject_reason = 'other' WHERE status = 4 AND reject_reason = '';
ALTER TABLE payout_requests
    DROP COLUMN resolution_reason,
    ADD CONSTRAINT payout_requests_amount_check CHECK (amount > 0),
    ADD CONSTRAINT payout_requests_status_check CHECK (status IN (1, 2, 3, 4, 20)),
    ADD CONSTRAINT payout_requests_code_check CHECK ((status IN (2, 3, 20)) = (transfer_code <> '')
        AND (transfer_code = '' OR transfer_code ~ '^AGR[0-9A-HJKMNP-TV-Z]{12}$')),
    ADD CONSTRAINT payout_requests_paid_check CHECK (status <> 3 OR paid_at IS NOT NULL),
    ADD CONSTRAINT payout_requests_approved_check CHECK ((status IN (2, 3, 20)) = (approved_at IS NOT NULL)),
    ADD CONSTRAINT payout_requests_failure_check CHECK ((status = 20) = (failure <> '')),
    ADD CONSTRAINT payout_requests_reject_check CHECK ((status = 4) = (reject_reason <> '')),
    ADD CONSTRAINT payout_requests_unclaimed_check CHECK (NOT unclaimed OR status IN (4, 20));
```

The other changes have no migration. A payout that was paid before `0013` gets a code that stands in no transfer, so that every paid payout has one. The transfer code of a payout is unique.

Words in the columns are `enumtext.Of` of the enum. Go passes every code as a parameter (`P/store/sql_words_test.go`). A query must repeat the condition of a partial index beside its parameters (`transfer_code <> ''`, `unclaimed`, `closed_at IS NULL`). With `transfer_code = $1` alone a generic plan cannot know that `$1` is not empty, and it scans the table.

## Transactions and locks

Order of locks in `payment`: order, payment row, receipt, transfer, undo rows, **seller, payout row, debt row**. Nothing in M8 takes an order or a payment row after the seller lock.

| Transaction | Steps |
|---|---|
| `ResolvePayout` | read the seller without a lock and refuse the caller's own; audit; seller lock; payout `FOR UPDATE`; the table of repeats; guards; way back; `AfterEntries` when the batch has an entry of SELLER, so not for `payout_unclaimed`; UPDATE with version; `TellPayout`; commit |
| `UserErased` | seller lock; `erased_accounts` ON CONFLICT DO NOTHING; payouts; commit |
| `CreateAdjustment` | seller lock; stored key; erased; target with the newest correction and the other items of its order, or open payouts; the balance against `expected_balance`; `OpenDebtRow` and the limit of the debt; INSERT row; items; batch; `AfterEntries`; commit. Two sellers with one key meet in the UNIQUE constraint: `ADJUSTMENT_KEY_TAKEN` |
| credit, undo, cash of an undo (`inUndoTx`) | as today; `Write` notes each new batch with a SELLER entry; at the end, when there is one, `AfterEntries`. The seller lock is held by then |
| `ReleaseOrder` | seller lock; INSERT; when inserted, the sum of this seller's entries of the order; `TellBalance`; commit |
| `SettleReceipt`, `SaveRefundTry`, `DecideProviderRefund` | as today; `TellUnmatched` in the same transaction |
| `RequestPayout` | seller lock; stored key; **`AccountErased`: refused**; the rest as today. Otherwise a request that waited for the erasure would store bank details that nobody empties again. It opens and closes no debt |
| `ChargeFee` | unchanged: it can neither open nor close a debt |

`TestEveryWriterOfASellerEntryLooksAtTheDebt` (change 3) lists the callers of `books.Write` with the reason of each that does not call `AfterEntries`.

**An erasure against a payout that comes back.** Both take the seller lock. Return first: the money stands in the wallet of a person who is then erased; the nightly rule `erased_wallet` finds it, and staff move it with a correction below 0. Erasure first: the money is unclaimed.

## Queries

| Read | Index |
|---|---|
| payouts by status, page | `(status, created_at, id)`, exists |
| payout by code, `transfer_code = $1 AND transfer_code <> ''`; unclaimed, `WHERE unclaimed` | the two partial indexes |
| open debts by age, with the balance of each seller of the page in one query and the sum of open payouts in another | `seller_debts_age_idx`, `ledger_entries_seller_idx`, `seller_id` index of payouts |
| corrections, all or of one seller | the two indexes of `wallet_adjustments` |
| open items with their amounts | `reconciliation_items_unresolved_idx`, the primary key of `reconciliation_amounts` |
| newest batch that took from a seller, only when a debt opens without a cause | `ledger_entries_seller_idx` |
| statement | `ledger_batches_order_idx`; the primary keys of `cod_sales`, `released_orders`; the order index of `payment_undos` |
| nightly: payouts changed in the period | `payout_requests_updated_idx` instead of two times |

Lists take 20 rows, at most 100, with a cursor that names the last row; a malformed one is `INVALID_ARGUMENT`.

## Base of `payment` in change 1

```go
// P/books
Adjustment Account = "adjustment"
KindPayoutUnclaimed, KindAdjustment, KindRepayment, KindWriteOff
func PayoutUnclaimedBatch(payoutID, sellerID string, amount int64) Batch            // key payout:<id>:back
func CorrectionBatch(kind Kind, id, sellerID, orderID string, amount int64) Batch   // key adjustment:<id>, reference id

// P/store/seller_money.go
type SellerMoneyRows struct {
	Payout    func(PayoutRequest) (outbox.Row, error)
	Balance   func(BalanceChange) (outbox.Row, error)
	Unmatched func(UnmatchedChange) (outbox.Row, error)
}
type BalanceChange struct {
	ID, SellerID string // ID: the order, the debt or the adjustment
	Change       paymentv1.SellerBalanceChange
	Amount       int64
	OrderID      string
	DebtCause    paymentv1.SellerDebtCause
	Reason       paymentv1.AdjustmentReason
	At           time.Time
}
type UnmatchedChange struct {
	ID, BuyerID, OrderID string
	Amount               int64
	Reason               UnmatchedReason
	State                paymentv1.UndoTransferState
	Method               PaymentMethod
	Version              int32
	At                   time.Time
}
func NewSellerMoney(ob *outbox.Store, rows SellerMoneyRows) *SellerMoney
func (m *SellerMoney) TellPayout(ctx context.Context, tx pgx.Tx, p PayoutRequest) error
func (m *SellerMoney) TellBalance(ctx context.Context, tx pgx.Tx, c BalanceChange) error
func (m *SellerMoney) TellUnmatched(ctx context.Context, tx pgx.Tx, c UnmatchedChange) error
func AccountErased(ctx context.Context, q DBTX, userID string) (bool, error)

// P/store/seller_debt.go
type SellerDebt struct {
	ID, SellerID string
	Cause        paymentv1.SellerDebtCause
	CauseBatchID string
	OrderID      string
	PeakAmount   int64
	OpenedAt     time.Time
	ClosedAt     *time.Time
}
type Entered struct {
	SellerID string
	Batches  []books.Batch              // written by this transaction, in their order
	Reason   paymentv1.AdjustmentReason // set by a correction
}
func NextDebt(open *SellerDebt, balance int64, e Entered, cause books.Batch, now time.Time) (*SellerDebt, *BalanceChange)
func (m *SellerMoney) AfterEntries(ctx context.Context, tx pgx.Tx, e Entered) error // debt, and the release before a late credit
func (m *SellerMoney) OpenDebtRow(ctx context.Context, tx pgx.Tx, sellerID string) (*SellerDebt, int64, error) // the open row, nil at 0 or more without one, and the balance; stores a missing row, tells nothing

// P/store/fake/seller_money.go, guarded by the mutex of InMemoryLedgerRepository
type memoryMoney struct // debts, erased accounts and the three lists of changes
func (m *memoryMoney) save() (restore func())
func (m *memoryMoney) afterEntries(e store.Entered) error
func (m *memoryMoney) openDebtRow(sellerID string) (*store.SellerDebt, int64)

// P/store/fake/books.go
type release struct { SellerID string; At time.Time } // in place of the boolean; the first release wins
```

- `cause` of `NextDebt` is read only to open a row. `AfterEntries` picks it: the last batch of `Entered` with a SELLER entry below 0, else the newest stored one. CORRECTED takes the id of the adjustment from the reference of its batch and the amount from its SELLER entry.
- The twin of `AfterEntries` uses the same `NextDebt`. Change 1 builds and tests `save`; change 3 calls it in the in-memory `inUndoTx`, which today restores only the maps that it lists, so a failed run leaves no debt and no event.
- The in-memory release keeps seller and time, and a second release changes neither. Change 3 keeps both when it adds the event.
- The three `Tell` functions write nothing for a reader in `erased_accounts`. So no event carries the id of an erased person, however old the erasure is, and no event needs a flag. `notification` still asks its own list for the minutes before `payment` has read `UserErased`.
- Outbox rows have the aggregate type `SellerMoney` or `UnmatchedMoney`, so a parked row never holds back an `UndoMoneyChanged`.
- `NewPostgresWalletRepository(pool, money)`, `NewPgAttemptStore(pool, ob, answer, money)` and `NewPostgresSettlementLedger(pool, ob, answer, money)`. The in-memory stores keep a list of the changes and have `erase(userID)`.
- Moved without a change, so that the lanes share no file: what `rpc/payment.go` has about payouts (`RequestPayout`, `ListPayoutHistory`, `toWirePayout`) to `rpc/payout.go`, the payout errors of `payment/service.go` to `payment/payout.go`.
- `rpc/payment.go` `errorRules` = the present rules + `payoutRules()` + `adjustmentRules()`, the last empty in `rpc/adjustment_errors.go` until change 3.

Wallet lines:

| Kind, account | Type |
|---|---|
| `adjustment`, ADJUSTMENT | ADJUSTMENT |
| `repayment`, BANK | DEBT_REPAID |
| `write_off`, ADJUSTMENT | DEBT_WRITTEN_OFF |
| `payout_unclaimed` | none |

Status of both lines of a payout: PENDING and PROCESSING read PENDING, COMPLETED, REJECTED and FAILED their own. There is no default branch for a status of the contract; the table test walks the enum.

## Refusals

| Reason | Code | When | Row and sender | Text in the admin app |
|---|---|---|---|---|
| `PAYOUT_STATE_CHANGED` | FAILED_PRECONDITION | table of repeats; replaces `PAYOUT_NOT_PENDING` | 2 | Yêu cầu này đã đổi trạng thái. Danh sách đã được tải lại. |
| `PAYOUT_MONEY_IS_BACK` | FAILED_PRECONDITION | COMPLETED for a payout that failed before or during its transfer | 2 | Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán, hoặc nằm ở Agora nếu lúc đó người bán đã xóa tài khoản. Nếu bạn đã chuyển tiền và tiền đã trở lại ví, hãy điều chỉnh ví để trừ lại số tiền này. |
| `PAYOUT_ACCOUNT_ERASED` | FAILED_PRECONDITION | APPROVED for an erased account | 2 | Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối. |
| `SELLER_BALANCE_SHORT` | as today | at APPROVED; the money is gone or held, by an order or by a ruling of M7 | 2 | Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối. |
| `SELLER_BANNED`, `PAYOUT_NOT_BOOKED` | as today | at APPROVED; the last at each way back | 2 | as today |
| `ADJUSTMENT_KEY_TAKEN` | ALREADY_EXISTS | the key with other content | 3 | Lần gửi này trùng với một điều chỉnh khác. Hãy mở lại biểu mẫu. |
| `ADJUSTMENT_TARGET_UNKNOWN` | FAILED_PRECONDITION | no such batch, no such open item, one that only one run has seen, or of another seller; a repayment or a write-off for a seller without an entry in the ledger | 3 | Không tìm thấy người bán hoặc bút toán này, hoặc sai lệch chưa được hai lần đối soát xác nhận. |
| `ADJUSTMENT_ALREADY_MADE` | FAILED_PRECONDITION | the batch or the item was corrected before, or the order of the item since the last comparison | 3 | Bút toán hoặc sai lệch này đã được điều chỉnh, hoặc đơn đã được điều chỉnh sau lần đối soát gần nhất. Hãy xem Điều chỉnh ví của người bán này. |
| `ADJUSTMENT_OTHER_ITEM_OPEN` | FAILED_PRECONDITION | ORDER_ZERO while another item of the order is open | 3 | Đơn này còn sai lệch khác chưa sửa. Hãy sửa sai lệch đó trước, rồi chạy lại đối soát. |
| `ADJUSTMENT_BOOKING_MISSING` | FAILED_PRECONDITION | the event of the booking has not been processed | 3 | Khoản này chưa được ghi vào ví. Hãy gửi lại sự kiện, không điều chỉnh ví. |
| `ADJUSTMENT_PAYOUT_OPEN` | FAILED_PRECONDITION | a write-off while a payout is PENDING or PROCESSING; WRONG_BOOKING above 0 that names the batch of such a payout when the batch is right | 3 | Người bán còn yêu cầu rút tiền chưa xong. Hãy xử lý yêu cầu đó trước. |
| `ADJUSTMENT_BALANCE_CHANGED` | FAILED_PRECONDITION | the balance of the seller is not `expected_balance`, for each reason | 3 | Số dư ví đã đổi sau khi mở biểu mẫu. Hãy xem số dư mới và các điều chỉnh gần đây trước khi xác nhận lại. |
| `ADJUSTMENT_ABOVE_DEBT` | FAILED_PRECONDITION | a write-off above the debt, or without one | 3 | Không thể xóa nhiều hơn khoản nợ hiện tại. |
| `ADJUSTMENT_SELLER_ERASED` | FAILED_PRECONDITION | WRONG_BOOKING above 0, or a repayment above the debt, for an erased seller | 3 | Người bán đã xóa tài khoản, không thể cộng tiền. |

All are for the audience `admin`. A missing or unfitting field (code, expected balance, key, target, a `release_banned` without APPROVED) is `INVALID_ARGUMENT` before the audit. An unknown payout is NOT_FOUND, before the audit.

No error text of these calls, INTERNAL included, repeats a value of the request or of a row: no id, amount, code or reference. The edge logs the text of `payment`, and the id of a batch holds the id of an order. What is needed to find a fault goes to the log of `payment`.

The admin app keeps the text of `PAYOUT_NOT_PENDING` until change 9, so its own branch stays green; change 2 replaces the row.

## Rights and audit

| Call | Who |
|---|---|
| `ResolvePayout` | staff with `payout.decide`, never for the own payout |
| `ListPayouts`, `ListPayoutHistory` of any seller | `payout.view` |
| `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems` | `wallet.adjust`; the first never for the own wallet |
| `ListSellerDebts`, and the debt in `GetWalletBalance` of any seller | `wallet.view` |
| `GetOrderStatement` | a seller who has something of the order in the books, `payment.view` |

`wallet.adjust`: area `finance`, sensitive, not owner only, view `wallet.view`; label "Điều chỉnh ví người bán". The owner has it through the catalogue, a group gets it by hand, and no migration of `identity` is needed. Change 1 lists the five RPCs in `internalRPCs` of the edge, change 5 takes them out. The edge maps the four staff calls to their permission; `GetOrderStatement` is shared and has no gate there. `CreateAdjustment` and `ResolvePayout` are forwarded once and never repeated.

Audit, before the change and fail-closed as today:

| Action | Target | Metadata |
|---|---|---|
| `payment.resolve_payout` | `payout`, its id | `outcome`, `release_banned` (only with APPROVED), `failure` or `reject_reason` |
| `payment.wallet_adjust` (new) | `user`, the seller | `reason`, `amount`, `key`, `batch` or `rule` and `subject`, `also_settles` (their number) |

One payout has up to three audit entries: approved, paid, returned.

## Nightly comparison

Owned by change 3, except the query behind `payout_entry` (change 2). Each rule also reads the subjects of its open items again. No text and no subject names a person; `batchText` loses the seller.

| Rule | Subject | Holds when |
|---|---|---|
| `payout_entry` (changed) | payout | it has its batch; COMPLETED has a transfer code; REJECTED and FAILED have exactly one way back, of the kind that `unclaimed` says; the others have none. Read by `updated_at`. One text for each part that is wrong, without the status |
| `order_zero` (changed) | order | an order whose goods are all undone, with or without its shipping: the SELLER entries are the shipping that was not undone, with the part of the platform voucher that paid it, plus what Agora compensates. That is 0 and the compensation when the undos took everything, 32,000 in the worked example without the fee. For a cash order only the xu and voucher part of it stands in the wallet. The formula is in the design of change 3. When the order has an `adjustment`, only the wallet is compared, and the compensation is computed from the undos and not read from the stored COMPENSATION, with the commission that the sale should have; the entries of each other seller sum to 0. Read too: the orders of the corrections of the period |
| `adjustment_entry` | adjustment | the row has its batch with the same seller, order, kind and amount, and each batch of these three kinds has its row |
| `seller_debt` | debt, or the last batch of the seller when there is no row | a seller whose entries sum below 0 has one open row whose peak is at least the debt, and no other seller has one. Read: sellers with a batch in the period, all open rows |
| `erased_wallet` | the last batch of the seller | an erased account has no balance above 0 |

**Amounts.** For each difference of the five rules that can be named the run stores in `reconciliation_amounts` the seller, the order and what his wallet lacks, less what corrections of the item or of its lines have repaired; `ListReconciliationItems` reads it. The rule of each amount is in the design of change 3. So no form needs a rule, a subject or an amount to be typed.

`ReconciliationOpenItems` covers the new rules, because the gauge follows the list `Rules`. M8 adds no alert; the tab "Cần chuyển tiền" shows the age of each payout.

## Notices

Consumer and group `notification.payment`, topic `payment.events`, dead letters `payment.events.notification.dlq`; names by code default (`PAYMENT_EVENTS_TOPIC`, `PAYMENT_EVENTS_DLQ_TOPIC`, `NOTIFICATION_PAYMENT_CONSUMER_GROUP`). The ten golden files of change 1 are a payout approved, paid, failed and rejected, an order released, a debt opened and closed, a correction, and loose money on its way and arrived. It reads the topic from its start and acknowledges every type, state and reader that the table does not name.

| Event | State | Reader | Code | Parameters | Link |
|---|---|---|---|---|---|
| `PayoutChanged` | PROCESSING | seller | 150 PAYOUT_APPROVED_SELLER | amount | /seller/wallet |
| | COMPLETED | seller | 151 PAYOUT_PAID_SELLER | amount | /seller/wallet |
| | FAILED | seller | 152 PAYOUT_FAILED_SELLER | amount, payout_failure | /seller/wallet |
| | REJECTED | seller | 153 PAYOUT_REJECTED_SELLER | amount, payout_reject_reason | /seller/wallet |
| `SellerBalanceChanged` | ORDER_RELEASED | seller | 154 MONEY_RELEASED_SELLER | order_id, amount | `/seller/orders/<order>` |
| | DEBT_OPENED | seller | 155 DEBT_OPENED_SELLER | amount, debt_cause, order_id? | /seller/wallet |
| | DEBT_CLOSED | seller | 156 DEBT_CLOSED_SELLER | amount (the peak), adjustment_reason? | /seller/wallet |
| | CORRECTED, above 0 | seller | 157 WALLET_CREDITED_SELLER | amount, adjustment_reason, order_id? | /seller/wallet |
| | CORRECTED, below 0 | seller | 158 WALLET_DEBITED_SELLER | amount (above 0), adjustment_reason, order_id? | /seller/wallet |
| `UnmatchedMoneyChanged` | ON_THE_WAY, version 1 | buyer | 160 UNMATCHED_MONEY_BUYER | amount, unmatched_reason, order_id? | order, else /account/orders |
| | PAID | buyer | 161 UNMATCHED_MONEY_ARRIVED_BUYER | amount, payment_method, order_id? | same |
| | PAID_BY_HAND | buyer | 162 UNMATCHED_MONEY_BY_HAND_BUYER | amount, order_id? | same |
| | STUCK, version 2 | buyer | 163 UNMATCHED_MONEY_DELAYED_BUYER | amount, order_id? | same |

- Type MONEY, which cannot be switched off. Staff get no notice.
- Version 1 and version 2 are the first time of each, so a retry by staff tells nothing twice and no extra mark is needed.
- 159 and 164 to 179 stay free.

```proto
// NotificationParams
optional platform.payment.v1.PayoutFailure payout_failure = 30;
optional platform.payment.v1.PayoutRejectReason payout_reject_reason = 31;
optional platform.payment.v1.SellerDebtCause debt_cause = 32;
optional platform.payment.v1.AdjustmentReason adjustment_reason = 33;
optional platform.payment.v1.UnmatchedMoneyReason unmatched_reason = 34;
```

## Words

| Code | Title | Body |
|---|---|---|
| 150 | Yêu cầu rút tiền đã được duyệt | Agora sẽ chuyển khoản {amount} đến tài khoản ngân hàng của bạn. |
| 151 | Tiền rút đã được chuyển khoản | Agora đã chuyển khoản {amount} cho bạn. Mã chuyển khoản có trong lịch sử rút tiền. |
| 152 | Khoản rút tiền không thành công | Khoản rút {amount} đã trở lại ví của bạn: {payoutFailure}. |
| 153 | Yêu cầu rút tiền bị từ chối | Khoản rút {amount} đã trở lại ví của bạn: {payoutRejectReason}. |
| 154 | Tiền của đơn đã hết thời gian giữ | Đơn {orderId}: {amount} trong ví không còn bị giữ. |
| 155 | Ví của bạn đang âm | Ví đang âm {amount}: {debtCause}{ofOrder}. Tiền bán hàng tiếp theo sẽ bù vào khoản này. |
| 156 | Ví của bạn không còn âm | Khoản âm trong ví, có lúc đến {amount}, đã được bù đủ.{correctionNote} |
| 157 | Agora đã cộng tiền vào ví của bạn | Ví được cộng {amount}{ofOrder}: {adjustmentReason}. |
| 158 | Agora đã trừ tiền trong ví của bạn | Ví bị trừ {amount}{ofOrder}: {adjustmentReason}. |
| 160 | Khoản thanh toán của bạn sẽ được trả lại | Agora nhận được {amount}{ofOrder} và sẽ trả lại đủ: {unmatchedReason}. |
| 161 | Khoản thanh toán đã được trả lại | {amount}{ofOrder} đã về {destination}. |
| 162 | Khoản thanh toán đã được chuyển khoản lại | Agora đã chuyển khoản {amount}{ofOrder} cho bạn. |
| 163 | Khoản trả lại chậm hơn dự kiến | Khoản {amount}{ofOrder} đang được Agora xử lý, bạn không cần làm gì. |

English, title and body:

| Code | Title | Body |
|---|---|---|
| 150 | Payout approved | Agora will transfer {amount} to your bank account. |
| 151 | Payout transferred | Agora transferred {amount} to you. The transfer code is in your payout history. |
| 152 | Payout failed | The payout of {amount} is back in your wallet: {payoutFailure}. |
| 153 | Payout rejected | The payout of {amount} is back in your wallet: {payoutRejectReason}. |
| 154 | Money of an order is no longer held | Order {orderId}: {amount} in your wallet is no longer held. |
| 155 | Your wallet is below zero | Your wallet is {amount} below zero: {debtCause}{ofOrder}. Your next sales will cover it. |
| 156 | Your wallet is no longer below zero | The debt in your wallet, {amount} at its highest, is covered.{correctionNote} |
| 157 | Agora added money to your wallet | Your wallet got {amount}{ofOrder}: {adjustmentReason}. |
| 158 | Agora took money from your wallet | Your wallet gave {amount}{ofOrder}: {adjustmentReason}. |
| 160 | Your payment will be returned | Agora received {amount}{ofOrder} and will return all of it: {unmatchedReason}. |
| 161 | Your payment was returned | {amount}{ofOrder} arrived in {destination}. |
| 162 | Your payment was transferred back | Agora transferred {amount}{ofOrder} to you. |
| 163 | The return of your payment is delayed | Agora is working on {amount}{ofOrder}. You do not need to do anything. |

"Released" never says "you can withdraw": a debt, another order or a hold of M7 may still stand against it. A paid payout says that Agora transferred the money and not that it arrived.

Phrases: `OF_ORDER` " của đơn {orderId}" / " of order {orderId}"; `CORRECTION_NOTE` " Lý do: {adjustmentReason}." / " Reason: {adjustmentReason}.". Both are empty without their value.

| Set | Texts, Vietnamese / English |
|---|---|
| `payoutFailure` | ACCOUNT_NOT_FOUND ngân hàng không tìm thấy số tài khoản / the bank did not find the account; ACCOUNT_CLOSED tài khoản nhận tiền đã đóng / the account is closed; NAME_MISMATCH tên chủ tài khoản không khớp / the name of the account does not match; BANK_REFUSED ngân hàng từ chối giao dịch / the bank refused the transfer; NOT_SENT Agora đã dừng lệnh trước khi chuyển / Agora stopped it before the transfer; RETURNED_BY_BANK ngân hàng trả lại tiền sau khi chuyển / the bank returned the money after the transfer; UNSPECIFIED chưa rõ lý do / reason unknown |
| `payoutRejectReason` | WRONG_ACCOUNT thông tin tài khoản nhận tiền chưa đúng / the bank details are not right; NOT_COVERED số dư có thể rút không đủ, vì tiền đã hoàn hoặc đang bị giữ / the money that can be paid out does not cover it, because it was refunded or is on hold; UNDER_REVIEW Agora đang kiểm tra gian hàng của bạn / Agora is reviewing your shop; ON_REQUEST bạn đã đề nghị hủy / you asked to cancel it; OTHER lý do khác, hãy liên hệ Agora / another reason, please contact Agora; UNSPECIFIED không nêu lý do / no reason given |
| `sellerDebtCause` | REFUND khoản hoàn cho người mua / a refund to the buyer; CORRECTION Agora sửa một bút toán sai / Agora corrected a wrong booking; UNSPECIFIED chưa rõ lý do / reason unknown |
| `adjustmentReason` | WRONG_BOOKING Agora sửa một bút toán sai / Agora corrected a wrong booking; DEBT_REPAID Agora đã nhận tiền chuyển khoản để trả nợ / Agora received a transfer meant for a debt; DEBT_WRITTEN_OFF Agora xóa nợ / a write-off by Agora; UNSPECIFIED không nêu lý do / no reason given |
| `unmatchedMoneyReasonBuyer` | ORDER_CANCELLED đơn đã hủy trước khi tiền đến / the order was cancelled before the money came; ORDER_NOT_PENDING đơn không còn chờ thanh toán / the order no longer waits for a payment; ALREADY_PAID đơn đã được thanh toán trước đó / the order was paid before; WRONG_AMOUNT số tiền khác với số cần trả / the amount is not the one to pay; DUPLICATE_PAYMENT bạn đã trả hai lần / you paid twice; UNKNOWN_ATTEMPT không tìm thấy lần thanh toán này / the payment was not found; UNSPECIFIED chưa rõ lý do / reason unknown |
| `reconciliationRule` | SETTLEMENT_ENTRY Ghi có của đơn / Credit of the order; COD_SHARE Phần Agora trả của đơn COD / Agora's part of a cash order; UNDO_BATCH Bút toán của khoản hoàn / Booking of a refund; ORDER_ZERO Đơn đã hoàn hết hàng / Order with all goods undone; PAYOUT_ENTRY Bút toán rút tiền / Booking of a payout; UNSPECIFIED Không xác định / Unknown |
| `payoutStatus` | + FAILED Không thành công / Failed |
| `payoutStatusStaff` | PENDING Chờ duyệt / To approve; PROCESSING Cần chuyển tiền / To transfer; COMPLETED Đã chuyển tiền / Transferred; FAILED Không thành công / Failed; REJECTED Đã từ chối / Rejected; UNSPECIFIED Không xác định / Unknown |
| `walletTransactionType` | + ADJUSTMENT Agora sửa bút toán / Correction by Agora; DEBT_REPAID Chuyển khoản để trả nợ / Transfer meant for a debt; DEBT_WRITTEN_OFF Agora xóa nợ / Debt written off |
| `walletEntryStatus` | + FAILED Không thành công / Failed |
| `erasedText` | + ACCOUNT Đã xóa / Erased |

Each of the new sets is a `Record` over the keys of its enum.

WRONG_AMOUNT says nothing about the order: `PlanReceipt` compares the amount first, so the order may be paid or cancelled. A write-off may cover a part of the debt, so its text never says that the debt is gone. A repayment may be more than the debt or come after it: its two texts say what the transfer was meant for and not that a debt was paid, and the surplus is a part of the line in the wallet.

## Pages

The designs of the two app changes fix the rest; these points are shared.

| Page | What |
|---|---|
| `/seller/wallet` | below the amounts a card only while the balance is below 0: "Đang nợ {amount} từ {ngày}", the cause with a link to the order, "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora." When only the cause is missing: "Chưa tải được lý do." Payout history: status, reason, day of the transfer, transfer code. Ledger with a cursor ("Trang sau") and not cut at 30 lines |
| `/seller/orders/[id]` | the card "Đối soát thanh toán": totals, net, whether the order is still held, then the entries. Cash order: "Bạn đã nhận {received} tiền mặt của đơn này. Khoản này không đi qua ví." NOT_FOUND: "Đơn chưa được đối soát vào ví" |
| `/admin/payouts` | tabs by `payoutStatusStaff` and "Tiền trả về không có chủ" (`unclaimed`); search by transfer code through a form that posts, never in the address. PENDING: "Duyệt", "Từ chối". PROCESSING: the balance of the seller, with the badge "Ví đang âm" below 0, or "Tiền đang bị giữ" with `money_short`; "Đã chuyển tiền" (full account, the transfer code with a copy button, one confirmation; the warnings of a ban, of a balance below 0 and of `money_short`; below 0 "Ví của người bán đang âm {số}. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công với lý do Agora đã dừng lệnh trước khi chuyển."), "Chuyển không thành công". COMPLETED: "Ngân hàng trả lại tiền" |
| `/admin/debts` "Nợ của người bán" | `wallet.view`; oldest first; amount, peak, cause, order, age, "Có yêu cầu rút tiền chưa xong ({số})" with the links "Chờ duyệt" and "Cần chuyển tiền", because the amount counts both; with `wallet.adjust` "Ghi nhận trả nợ" and "Xóa nợ", the second off while a payout is open |
| `/admin/adjustments` "Điều chỉnh ví" | `wallet.adjust`; first the open items of the nightly comparison, then the corrections, newest first. The form opens from an item, here or in the wallet, or from a line of the wallet, with seller, target, reason, direction and amount filled in; the amount can be changed, there is no note; it shows the balance and sends it as `expected_balance`; after `ADJUSTMENT_BALANCE_CHANGED` it reads the balance again and shows the latest corrections of the seller above the button; the key is made when the form opens and kept until success. Further items of the order are ticked in a list, and the confirmation names them; after the booking the page lists rule and subject of each settled item and not their number |
| `/admin/wallets` | "Ghi nhận trả nợ" also without a debt, as a form to confirm like the others. With M7 below "Đang giữ" the line "Trong đó {số} chờ trả tiền mặt theo phán quyết." while `held_for_rulings` (field 4) is above 0. The line belongs to lane 8; when M7 is not on `main` yet, whoever of the two steps merges second adds it |
| `/admin/payments` | the statement by order id, also when no payment is found; "Đơn này còn có bút toán của người bán khác" with links to their wallets |

A read that fails says "Chưa tải được", never "no debt" or "no entries". No page adds up amounts.

## Release

1. Changes 1 to 8 and sections 2 (e2e) and 4 (docs) of change 9 reach `main` in one PR. A merge releases to `dev` by itself and then runs the scenarios of the released services; the older ones press buttons that are gone.
2. `payment` runs `0012` and `0013` at its start. The order of `payment` and `notification` does not matter: the group `notification.payment` is new and starts at the beginning of the topic.
3. `payment`, `gateway` and the two apps together: the older admin page cannot complete a payout, and the newer one needs the approval.
4. The topic `payment.events.notification.dlq` stands in the local list and in the job of the cluster before the consumer starts.
5. The removals of change 9 (its section 3) are the last PR: `GetOrderSettlement` with its messages, `can_complete`, `ResolvePayoutRequest.reason`, `PayoutRequest.resolution_reason`, with reserved numbers and names.

## Decisions

- **Codes for rejection and failure, no typed text.** A notice may hold no typed text, a typed reason can hold an account number, and the owner chose fixed reasons for returns in M5.
- **`RETURNED_BY_BANK` only from COMPLETED, the other codes only from PROCESSING.** So "not sent" from a page that is out of date cannot reopen a payout that a colleague has just paid.
- **The system makes the transfer code.** Finance pages avoid typing (owner, 2027-01-01). A typed reference could be wrong and could not be corrected; the code cannot.
- **The seller reads the transfer code in his payout history.** He finds it in the content of the transfer and can ask his bank. It is in no notice and no event.
- **`money_short` warns and does not block.** M7 accepts that a ruling does not stop an approved payout. The cash that the seller owes the buyer would lose its cover in silence, so staff who have not sent the money yet see it and can choose NOT_SENT.
- **A table of erased accounts and not a column on payouts.** An erased seller without a payout and an erased buyer must be known too. The ledger keeps the same ids for the books.
- **Three reasons for a correction.** The reason decides the account; staff never pick one. A wrong commission stays wrong in COMMISSION, and its counter value stands in ADJUSTMENT.
- **A correction settles what staff name.** Settling all items of the order would also silence a fault that nobody has repaired. The cost is a second field for the rare fault that shows under two rules.
- **The amounts are stored by the nightly run and not computed by the call.** Most rules need the order as `order` has it, and a synchronous call from `payment` for a staff page would break ADR-0029. An amount of other texts is shown with `compare_again` and is not offered.
- **No state on a correction and no approval RPC.** D6 adds them when a second person works on money. It also needs `LOG_KEY_FP_SECRET` in every environment, because the fingerprints are then compared.
- **`ListSellerDebts` is new to the plan.** Section 9 wants a list by age; the plan named no read for it. `wallet.view` opens it, because it shows what the wallet shows.
- **No `held` in the statement.** `queryFunds` stays the only calculation of held money; the statement says whether the order is released.
- **`SellerBalanceChanged` has no version.** Each of its facts happens once and has its own event id.
- **The plan's `sent_at` is `approved_at` and `paid_at`.** Two facts need two times.

## Settled by the owner on 2027-01-01

| # | Question | Answer |
|---|---|---|
| Q1 | May staff type a reason for a rejection? | No, one of five reasons |
| Q2 | A bank returns money of a person whose account was deleted | It stays with Agora in a list of its own, neither paid out nor income, until the owner decides |
| Q3 | Is the seller told of each order whose money is free? | Of each order, not once a day |
| Q4 | May the buyer read the statement of his order? | No, only its seller and staff |
| Q5 | May a member who also sells decide about the own payout? | No, another member does it. A marketplace with one member who also sells needs a second one |
| P1 | Staff typed a wrong bank reference for a payout | Cannot happen: the system makes the transfer code, staff copy it and confirm with one button |
| W1 | A seller pays more than he owes, or sales covered the debt before | The rest goes into his wallet |
| W2 | How does a correction open? | From an item or a batch, with amount and reason filled in. The amount can be changed, there is no note |
| W3 | Does a repayment need its bank reference? | No. Staff confirm a filled form and change at most the amount |
