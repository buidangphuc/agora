## Context

Checked against `main` at `3b676138f` on 2027-01-01. `O` = `contexts/ordering/order/internal`, `E` = `contexts/community/engagement/internal`, `P` = `contexts/payment/payment/internal`, `N` = `contexts/messaging/notification/internal`, `V` = `packages/web/contract/src/views`, `A` = `apps/admin/src`.

This is the one design of step M7 "Disputes" of `plans/money-flows/plan.md`. It fixes every table, state, transaction, event, number, text and decision that two parts share. The other changes of the step point here and add only what one part needs for itself.

What is wrong today:

| Fact | Where |
|---|---|
| The release of the seller's money knows no dispute | `O/store/returns_closed.go:23` |
| A ruling on a return that is already REFUND_DECIDED is dropped, so it changes nothing on cash | `O/events/dispute.go:102`, `O/store/return.go` `RuleReturn` |
| A ruling for the seller and a rejected dispute are dropped before anything is read | `O/events/dispute.go:72` |
| The sweep of day 7 ends reported cash while a dispute about it is open | `O/store/cash_claim.go` `ListReportedCash` |
| The value of a rejected return of a cash order is kept from goodwill for ever, because `order` does not know which rejections are disputed | `O/store/goodwill.go:44` `goodwillReserves` |
| The dispute is stored without a transaction and without an event | `E/store/dispute.go:118` |
| Nobody is told of a dispute or a ruling, and the card does not change | `N/events/undo_notices.go` |

## The changes of the step

| # | Change | Lanes | Needs |
|---|---|---|---|
| 1 | `dispute-contract` | contract and words | nothing |
| 2 | `dispute-holds-in-order` | order and gateway | 1 |
| 3 | `disputes-hold-first` | engagement | 1 |
| 4 | `cash-debts` | payment | 1 |
| 5 | `notices-of-disputes` | notification | 1 |
| 6 | `disputes-in-apps` | buyer; seller; admin; e2e and infra | 1; its e2e lane also 2 to 5 |
| 7 | `disputes-removals` | one lane | 2 to 6 |

2 to 5 and the three app lanes of 6 run side by side, each in its own worktree from the commit of 1. Then the e2e lane, then 7.

### Who owns which files

| Lane | Owns | Also changed by M6 or M8 | How the conflict stays small |
|---|---|---|---|
| contract | `contracts/**`, `packages/go/pkg/auditx/catalogue.go`, `V/**`, `packages/web/ui/src/adapters/UndoCard.tsx` and its test, and for this one commit the files listed under "One commit" | M6: `order.proto`, `V/{undos,notifications}.ts`, `V/labels/**`, `UndoCard.tsx`; M8: `payment.proto`, `notification.proto`, `V/labels/**`, the audit catalogue | own numbers, new entries in one block at the end of each list; the count of audit actions is set at the merge |
| order | `contexts/ordering/**` and `edge/gateway/**` | M6: `O/store/{undo,undo_input,return,stage,undo_actions}.go`, `O/store/fake/return.go`, `O/rpc/{return,undo_list}.go`, README, FEATURES, gateway policy; M8: gateway policy | the code of M7 is in new files: `O/store/{dispute_hold,dispute_ruling,dispute_metrics}.go`, `O/order/dispute_hold.go`, `O/rpc/dispute_hold.go`; the shared files get one call each |
| engagement | `contexts/community/**` | nobody | - |
| payment | `contexts/payment/**`, `docs/runbooks/reconciliation.md` | M8: `P/store/ledger.go` (only M7 edits `sellerFundsSQL` and `queryFunds`), `P/settlement/handler.go`, `P/reconcile/money.go`, `schema_pg_test.go`, README | new files `P/store/cash_debt.go`, `P/reconcile/cash_debt.go`; whoever merges second adds both counts |
| notification | `contexts/messaging/**` | M6 and M8: `N/events/{order,undo_notices}.go` | new file `N/events/dispute_notices.go`, called from three places |
| buyer | `apps/buyer/**` | M6: return form and card | only `features/dispute/**`, `UndoSection.tsx` |
| seller | `apps/seller/**` | M6: return card; M8: wallet page | one line on the wallet page |
| admin | `apps/admin/**` | M6: return view; M8: finance pages | `features/dispute/**`, `DisputeCasesPanel.tsx`, `features/undos/**`, `domain/areas.ts` |
| e2e and infra | `e2e/**`, `infra/observability/**`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/alerts.md` | M8: alerts | own group `marketplace-dispute` |
| removals | what is left of `DisputeResolved`, `can_escalate`, `defendant_id`, `GetReturnRequest` in engagement, in every folder; `contracts/buf.yaml` (`platform/engagement/v1/events.proto` under MESSAGE_NO_DELETE); `docs/architecture/{CONTEXT_MAP,DATA_ARCHITECTURE}.md`, the "As built" lines of ADR-0029 and of `plans/money-flows/plan.md` | M6: `O/rpc/return.go` | last, after both |

Every unit and app has its own `README.md` and `FEATURES.yaml`; the lane that owns the unit writes them. `contracts/testdata/refusal-reasons.json` is compared with the code of the services and with the words of the apps, so each row is added with the code that sends it: order and engagement add their rows, the app lanes add the words, and the comparison is green when all lanes are merged. `contracts/event_types_contract_test.go` is compared with the code too: the order lane changes its line for `order`.

**One commit.** New enum values make tests of other units red. The contract lane changes these with the contract, and the lanes find a green suite:

| File | What |
|---|---|
| `O/store/stage.go`, one field `Disputed bool` in `OrderReturn` and in `Undo` | the stage IN_DISPUTE; nobody sets the field yet |
| `O/events/{return_changed,undo_progressed}.go`, `O/store/return.go` (`ReturnChange.WasDisputed`, `ReturnChange.DisputeID`) | `previous_stage`, `payment_method` and the event id of a dispute |
| `O/events/testdata/*.golden.json` and their test | the golden files below |
| `O/store/stage_test.go` | a row for a disputed claim and a disputed cash |
| `E/events/dispute_changed.go`, its test and golden files | the one function that builds `DisputeChanged`; nobody calls it yet |
| `N/store/notice_code_pg_test.go` | one parameter more: 21 fields |
| `N/events/{audience,undo_notices}_test.go` | IN_DISPUTE among the named stages, and a list `notYetWritten` with the codes 130 to 137, which lane 5 deletes |
| `edge/gateway/internal/edge/rpc_classification_test.go` | both new RPCs as internal; lane 2 takes `CloseDisputeHold` out |
| `A/features/admin/domain/auditCatalogue.ts` | the word of the new audit action |

## Numbers

| Where | Taken by M7 |
|---|---|
| `UndoStage` | 20 `IN_DISPUTE`. `SELLER_OWES_RULED` is 12 since M5 and stays |
| `UndoQueue`, `UndoAction` | 20 each. They had no reserved range; 20 leaves the next free numbers to M6 |
| `NotificationCode` | 130 to 137 |
| `NotificationParams` | 25 |
| `ReturnChanged` | 45, 46 |
| `UndoDecided`, `UndoProgressed` | none; what they carry is enough |
| `OrderUndo` | 45 to 49 |
| `GetWalletBalanceResponse` | 4 |
| `Dispute` 13 to 16, `ResolveDisputeRequest` 5 | nobody else changes `engagement.proto` |
| migrations | order `0014`, payment `0012`, engagement `0002`; the next free number at the merge |

## `order.proto`

```proto
enum UndoStage {  // existing
  UNDO_STAGE_IN_DISPUTE = 20; // the buyer disputes a rejection or the cash, and Agora has not ruled yet
}
enum UndoAction {  // existing
  UNDO_ACTION_CLOSE_DISPUTE_HOLD = 20;
}
enum UndoQueue {  // existing
  UNDO_QUEUE_IN_DISPUTE = 20;
}

// OpenDisputeHold holds the money of an order for a dispute that the caller is about to store. Internal: requires a service principal with the
// scope order.dispute_hold; every other principal gets PERMISSION_DENIED. NOT routed at the gateway. It checks and holds in one transaction.
// A hold that no DisputeChanged has confirmed is taken over by the new dispute_id, also when the time to dispute has passed since.
// INVALID_ARGUMENT for an empty field. NOT_FOUND for an unknown return, another order or a buyer who did not place it. ALREADY_EXISTS with reason
// DISPUTE_OPEN when a confirmed hold is open. FAILED_PRECONDITION with reason DISPUTE_NOT_ALLOWED when the return cannot be disputed now.
rpc OpenDisputeHold(OpenDisputeHoldRequest) returns (OpenDisputeHoldResponse);
// CloseDisputeHold ends a hold for which no dispute was ever announced. For a user with dispute.decide, audited first as return.dispute_hold_close.
// Only 24 hours after the hold was opened and only without a confirmation, else FAILED_PRECONDITION with reason DISPUTE_HOLD_NOT_CLOSABLE: a dispute
// that exists ends by its ruling. INVALID_ARGUMENT for a note that is blank or over 500 characters. NOT_FOUND for an unknown return.
rpc CloseDisputeHold(CloseDisputeHoldRequest) returns (CloseDisputeHoldResponse);

message OpenDisputeHoldRequest {
  string return_id = 1;
  string order_id = 2;
  string dispute_id = 3; // chosen by the caller before the call
  string buyer_id = 4;
}
message OpenDisputeHoldResponse {
  string seller_id = 1;
  int64 award_limit = 2; // the most that a ruling for the buyer can give now: money plus xu of a claim, or the cash that the seller owes
  bool award_fixed = 3;  // the refund is decided already: a ruling gives all of award_limit or nothing
}
message CloseDisputeHoldRequest {
  string return_id = 1;
  string note = 2; // 1 to 500 characters
}
message CloseDisputeHoldResponse {}

message OrderUndo {  // existing
  // For all readers.
  bool cash_reported = 45;  // IN_DISPUTE only: the seller says that he paid the cash
  int64 awarded_value = 46; // what a ruling awarded with this refund, money plus xu; 0 without one
  // For staff. Only while a dispute holds the money.
  string dispute_id = 47;
  google.protobuf.Timestamp dispute_opened_at = 48;
  bool dispute_unconfirmed = 49; // no dispute was announced for the hold yet
}
message ReturnChanged {  // existing
  UndoStage previous_stage = 45; // UNSPECIFIED for a new return
  platform.payment.v1.PaymentMethod payment_method = 46; // of the order
}
```

Comments that change:

| Where | New text |
|---|---|
| `UndoStage` | "A dispute has its value since M7. Goods on their way back (logistics wave 3) get theirs with that step." |
| `UNDO_ACTION_DISPUTE` | "the calls of engagement ask order again" |
| `ListOrderUndos` | the readers are the buyer, the seller and a user with return.view, refund.view or dispute.view |
| `ListUndoWork` | "The queues WAITING_SELLER, SELLER_OWES and OWES_RULED need return.view, IN_DISPUTE dispute.view, the others refund.view." |
| `ReturnChanged` | "Event id return-changed:<return_id>:<status>. A dispute that opens or ends without a new status is told with the status unchanged and the event id return-disputed:<return_id>:<dispute_id>:<opened or closed>; a reader that follows the status compares it with previous_status." |
| `UndoProgressed` | "IN_DISPUTE and the stage after it are told here too; money_state is the true state of the cash also then" |
| `GetUserObligationsResponse.open_returns` | "also a return whose money a dispute holds, for both sides" |
| `UndoDecided.stage` | "payment opens a cash debt from SELLER_OWES_RULED" |

`UndoDecided` gets no field. `actor` DISPUTE says that it is a ruling, and `stage` SELLER_OWES_RULED that the cash is owed by ruling. A new field would rewrite nine golden files and `undo-series.json`, which M6 writes again at the same time.

## `engagement.proto` and its events

```proto
message Dispute {  // existing
  int64 awarded_value = 13; // VND, money plus xu; set with BUYER_FAVOUR
  int64 award_limit = 14;   // the most that can be awarded, as order answered when the dispute was opened
  bool award_fixed = 15;    // only all of award_limit can be awarded
  int32 version = 16;       // 1 when opened, one more with every change of status
}
message ResolveDisputeRequest {  // existing
  int64 awarded_value = 5; // 1 to award_limit with BUYER_FAVOUR, exactly award_limit when award_fixed; 0 with everything else
}

// A dispute was opened or its status changed. Topic engagement.events, key = order id, event id "dispute-changed:<dispute_id>:<version>",
// envelope type "platform.engagement.v1.DisputeChanged". A new note alone is no change. No free text and no party; resolver_id is the user of staff.
message DisputeChanged {
  string dispute_id = 1;
  string order_id = 2;
  string return_id = 3;
  DisputeStatus status = 4;
  DisputeStatus previous_status = 5; // UNSPECIFIED for OPEN
  DisputeRuling ruling = 6;          // set for RESOLVED
  int64 awarded_value = 7;           // above 0 exactly with BUYER_FAVOUR
  int32 version = 8;
  string resolver_id = 9;            // empty for OPEN
  google.protobuf.Timestamp changed_at = 10;
}
```

- The comment of `CreateDispute` says: `return_id` is required; the seller comes from `order` and `defendant_id` is not read; `FAILED_PRECONDITION` with `DISPUTE_NOT_ALLOWED`; `ALREADY_EXISTS` with `DISPUTE_OPEN`; `UNAVAILABLE` when `order` cannot be reached, and a repeat is then safe.
- The comment of `ResolveDispute` loses "OPEN to RESOLVED is also allowed". The code and the spec refuse it (`E/engagement/dispute.go` `allowedTransition`).
- `DisputeResolved`, `CreateDisputeRequest.defendant_id` and `OrderReturn.can_escalate` stay in the contract until `disputes-removals`. `engagement` writes only `DisputeChanged` from its first commit, and `order` reads only that. Writing both would need a rule against applying a ruling twice, for no reader.

## `notification.proto` and `payment.proto`

```proto
message NotificationParams {  // existing
  optional bool order_money_held = 25; // the order was paid online, so its money waits for the ruling
}
message GetWalletBalanceResponse {  // existing
  int64 held = 3;            // comment: proceeds of orders that can still be returned or disputed, and held_for_rulings; at most the balance
  int64 held_for_rulings = 4; // the part of held that waits for cash that a ruling told the seller to pay. Contained in held, not added to it
}
```

| Code | Parameters | Link |
|---|---|---|
| 130 `DISPUTE_OPENED_SELLER` | order_id, amount (what is disputed), order_money_held? | seller, returns |
| 131 `RULED_REFUND_BUYER` | order_id, amount? (money), xu?; at least one of the two | buyer, returns |
| 132 `RULED_REFUND_SELLER` | order_id, amount (money and xu) | seller, returns |
| 133 `SELLER_OWES_RULED_BUYER` | order_id, amount (cash), xu? | buyer, returns |
| 134 `SELLER_OWES_RULED_SELLER` | order_id, amount (cash) | seller, returns |
| 135 `DISPUTE_NOT_UPHELD_BUYER` | order_id, amount? (cash that the seller still owes) | buyer, returns |
| 136 `DISPUTE_NOT_UPHELD_SELLER` | order_id, amount? (cash that the seller still owes) | seller, returns |
| 137 `DISPUTE_ENDED_BY_BUYER_SELLER` | order_id, amount (cash) | seller, returns |

The suffix names the reader, and the type is MONEY, as for 100 to 118. 26 to 29 and 138 to 149 stay free.

Audit action `return.dispute_hold_close`, target `return_request`, word "Đóng khoản giữ của khiếu nại": `packages/go/pkg/auditx`, `contracts/testdata/audit-catalogue.json`, the list and the count (47) in `audit.proto`, `auditCatalogue.ts`.

## Golden files

| File | Written by the builder of | Read by |
|---|---|---|
| `O/events/testdata/return_changed_{rejected,dispute_opened,dispute_closed}.golden.json` | `BuildReturnChangedOutboxRow` | notification |
| `O/events/testdata/undo_progressed_{dispute_opened,ruled,dispute_closed}.golden.json` | `BuildUndoProgressedOutboxRow` | notification; payment (`ruled`) |
| `O/events/testdata/undo_decided_ruled_{provider,cash}.golden.json` | `BuildUndoDecidedOutboxRow` with the actor DISPUTE | notification, payment |
| `E/events/testdata/dispute_changed_{opened,investigating,ruled_for_buyer,ruled_for_seller,rejected}.golden.json` | `DisputeChangedRow` | order |

`DisputeChangedRow(ctx, *engagementv1.DisputeChanged)` sets the event id, the key and `occurred_at` = `changed_at`.

## Tables

### `order_db`, migration `0014_dispute_holds`

```sql
CREATE TABLE order_dispute_holds (
    dispute_id      TEXT PRIMARY KEY,
    return_id       TEXT NOT NULL REFERENCES order_returns (id) ON DELETE CASCADE,
    order_id        TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    opened_at       TIMESTAMPTZ NOT NULL,
    asked_at        TIMESTAMPTZ NOT NULL,
    confirmed_at    TIMESTAMPTZ,
    closed_at       TIMESTAMPTZ,
    close_reason    TEXT NOT NULL DEFAULT '',
    close_note      TEXT NOT NULL DEFAULT '',
    dispute_until   TIMESTAMPTZ,
    dispute_version INT NOT NULL DEFAULT 0,
    CONSTRAINT order_dispute_holds_close_check CHECK ((closed_at IS NULL) = (close_reason = '')),
    CONSTRAINT order_dispute_holds_reason_check CHECK (close_reason IN
        ('', 'ruled_for_buyer', 'ruled_for_seller', 'dispute_rejected', 'cash_confirmed', 'closed_by_staff')),
    CONSTRAINT order_dispute_holds_staff_check CHECK (
        (close_reason = 'closed_by_staff') = (close_note <> '') AND (dispute_until IS NULL OR close_reason = 'closed_by_staff'))
);
CREATE UNIQUE INDEX order_dispute_holds_open_key ON order_dispute_holds (return_id) WHERE closed_at IS NULL;
CREATE INDEX order_dispute_holds_order_idx ON order_dispute_holds (order_id);
CREATE INDEX order_dispute_holds_queue_idx ON order_dispute_holds (opened_at, return_id) WHERE closed_at IS NULL;

ALTER TABLE order_undos
    ADD COLUMN awarded_value BIGINT NOT NULL DEFAULT 0 CONSTRAINT order_undos_awarded_check CHECK (awarded_value >= 0),
    ADD COLUMN ruled_at      TIMESTAMPTZ;
```

- `opened_at` is the first try and never moves: age, queue and alerts count from it. `asked_at` is the last try.
- Closed rows stay. They tell a late OPEN from a new one, and they say that a matter was disputed already.
- `dispute_until` gives back the time that an unconfirmed hold took from the buyer. Only a close by staff sets it.
- `awarded_value` is set only on an undo that the ruling writes. `ruled_at` is set whenever a ruling makes the seller owe cash.

### `engagement_db`, migration `0002_dispute_awards`

```sql
DELETE FROM disputes WHERE return_id = '' OR status IN ('OPEN', 'INVESTIGATING');
DROP INDEX uq_disputes_open_return;
ALTER TABLE disputes
    ALTER COLUMN return_id DROP DEFAULT,
    ADD COLUMN awarded_value BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN award_limit   BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN award_fixed   BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN version       INT     NOT NULL DEFAULT 1,
    ADD CONSTRAINT disputes_return_check CHECK (return_id <> ''),
    ADD CONSTRAINT disputes_award_check CHECK (awarded_value BETWEEN 0 AND award_limit AND (awarded_value = 0 OR ruling = 1));
CREATE UNIQUE INDEX uq_disputes_open_return ON disputes (return_id) WHERE status IN ('OPEN', 'INVESTIGATING');
```

The rows that go have no hold and no limit, so nobody could rule on them. There is no real data.

### `payment_db`, migration `0012_cash_debts`

```sql
CREATE TABLE cash_debts (
    undo_id   TEXT PRIMARY KEY REFERENCES payment_undos (undo_id),
    order_id  TEXT NOT NULL,
    seller_id TEXT NOT NULL CHECK (seller_id <> ''),
    amount    BIGINT NOT NULL CHECK (amount > 0),
    opened_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ
);
CREATE INDEX cash_debts_open_idx ON cash_debts (seller_id) INCLUDE (amount) WHERE closed_at IS NULL;
```

The plan names no `order_id`; the comparison with `order` and the staff who look for it need it. The table writes no ledger batch and opens no seller debt of M8.

## The hold

| State of a hold | Money | Stage | DISPUTE offered | Can end by |
|---|---|---|---|---|
| open, not confirmed | held | as before | again from `asked_at` + 1 minute | confirmation, a ruling, the buyer confirms the cash, staff after 24 h |
| open, confirmed | held | IN_DISPUTE | no | a ruling, a rejected dispute, the buyer confirms the cash |
| closed | not held | by the claim and the cash | by the rule below | - |

Held means, from `OpenDisputeHold` on: the order is not released, the sweep of day 7 passes over the return, the value of the claim is kept from new returns and goodwill, neither account can be deleted, and staff cannot close the cash.
The stage and the notices wait for the confirmation, so nobody reads of a dispute that was never stored.
The minute without a button is the time in which the message travels. `OpenDisputeHold` itself accepts a takeover at once.

**When a return can be disputed** (`MayDispute` in `O/store/dispute_hold.go`; `CanEscalate` is its second row). The first row that matches wins. The offer in `allowed_actions` and the check of `OpenDisputeHold` are this one function.

| # | State | Answer |
|---|---|---|
| 1 | a confirmed hold is open | no, `DISPUTE_OPEN` |
| 2 | an unconfirmed hold is open | yes, it is taken over |
| 3 | the order is released (`returns_closed_at`) or cancelled | no |
| 4 | the last hold that ended by a ruling or a rejected dispute closed after the state of the return began (`status_changed_at` of the rejection, `money_state_at` of the cash) | no: each state is disputed once |
| 5 | a closed hold has `dispute_until` after now | yes |
| 6 | REJECTED, order SHIPPED; or COMPLETED and the rejection is younger than 7 days or the return window is open | yes, when a ruling could give at least 1 đồng |
| 7 | SELLER_OWES from `dispute_from` on; SELLER_SAYS_PAID for 7 days | yes |
| 8 | everything else | no |

Row 4 lets a buyer whose dispute was rejected object once more when the seller later reports the cash as paid. Without it he could not answer a false report.

**The seven days stand still.** When staff close an unconfirmed hold: `held` = now minus the later of `opened_at` and the start of the state.
`dispute_until` = end of the time as it was (`StageDeadline`, never before `opened_at`) + `held` for REJECTED and SELLER_SAYS_PAID, and empty for SELLER_OWES, which has no end. `StageDeadline`, `MayDispute`, the sweep and the release read it. A confirmed hold never gives time back, because its end settles the matter.

## The table of rulings and actions

"Hold" says what happens to an open hold of the return. Every row is one transaction. Every ruling works without a hold too.

| Action, actor | Claim or cash | Result | Hold | Event | Notices |
|---|---|---|---|---|---|
| `CreateDispute`, buyer | `MayDispute` yes | nothing else | opened or taken over | - | - |
| | `MayDispute` no | refused | - | - | - |
| `DisputeChanged` OPEN or INVESTIGATING | REJECTED | stage IN_DISPUTE | confirmed | `ReturnChanged`, actor BUYER | 130 |
| | SELLER_OWES, SELLER_SAYS_PAID | stage IN_DISPUTE | confirmed | `UndoProgressed`, actor BUYER | 130 |
| | every other | nothing | none is opened | - | - |
| ruling for the buyer | PENDING, APPROVED, REJECTED, order paid online | REFUND_DECIDED, undo with the awarded value | ruled_for_buyer | `ReturnChanged`, `UndoDecided`, actor DISPUTE | 131, 132 |
| | the same, cash order | REFUND_DECIDED, undo in SELLER_OWES_RULED, `ruled_at`, COD flag | ruled_for_buyer | the same | 133, 134 |
| | the same, cash order, money part 0 | REFUND_DECIDED, undo in NOTHING_TO_SEND | ruled_for_buyer | the same | 131, 132 |
| | SELLER_OWES, SELLER_SAYS_PAID | SELLER_OWES_RULED, `ruled_at`, COD flag; amounts stay | ruled_for_buyer | `UndoProgressed`, actor DISPUTE | 133, 134 |
| | SELLER_OWES_RULED, CASH_DONE, CASH_CLOSED, refund through the provider | nothing | ruled_for_buyer | - | - |
| | nothing is left of the order | claim stays REJECTED | ruled_for_buyer | - | -; the record goes to the DLQ |
| | the undo cannot be calculated | nothing | **stays open** | - | -; the record goes to the DLQ, once |
| ruling for the seller | PENDING, APPROVED | nothing | ruled_for_seller | - | - |
| | REJECTED | its value is free again | ruled_for_seller | `ReturnChanged`, actor DISPUTE | 135, 136 |
| | SELLER_SAYS_PAID | CASH_DONE | ruled_for_seller | `UndoProgressed`, actor DISPUTE | 135, 136 |
| | SELLER_OWES | CASH_CLOSED | ruled_for_seller | the same | 135, 136 |
| | every other | nothing | ruled_for_seller | - | - |
| dispute rejected by staff | REJECTED, SELLER_SAYS_PAID | as a ruling for the seller | dispute_rejected | the same | 135, 136 |
| | SELLER_OWES | stays: the seller still owes the cash | dispute_rejected | `UndoProgressed`, actor DISPUTE | 135, 136 with the amount |
| any ruling | order CANCELLED | nothing, one WARN | closed | - | - |
| `ConfirmCashReceived`, buyer | open cash, hold open | CASH_DONE | cash_confirmed | `UndoProgressed`, actor BUYER | 137 when the hold was confirmed |
| `ReportCashPaid`, seller | SELLER_OWES, hold open | SELLER_SAYS_PAID | stays | none when confirmed: the stage does not change | - |
| `CloseCashClaim`, staff | hold open | refused, `RETURN_STATUS_NOT_ALLOWED` | stays | - | - |
| sweep of day 7 | SELLER_SAYS_PAID, hold open or `dispute_until` ahead | passed over | stays | - | - |
| `CloseDisputeHold`, staff | not confirmed, 24 h old | nothing; `dispute_until` | closed_by_staff | - | - |
| | confirmed, younger, or none | refused, `DISPUTE_HOLD_NOT_CLOSABLE` | stays | - | - |
| release of the order | hold open or `dispute_until` ahead | not released | stays | - | - |

- When the buyer confirms the cash during a dispute, the dispute is still open in `engagement`. Staff see "Khoản hoàn này đã xong" on its card and end it; the ruling changes nothing.
- An event is written only when the stage changed. So a ruling on a hold that was never confirmed does not send "từ chối" a second time.
- A ruling for the buyer that changes something is audited first as `return.dispute_refund`, now with `awarded_value` in the metadata and also for cash. The other outcomes are named by `dispute.resolve` of `engagement` and need no audit here, so they do not wait for `audit`.
- A cancelled order cannot have a hold: a claim needs `delivered_at`, and a delivered order cannot be cancelled. The rule for the release of a cancelled order does not change.

**The awarded value.** `award_limit` is the value of the undo that `PlanUndo` with the actor DISPUTE gives for the claim at that moment; with M6 it holds the shipping fee that a ruling always gives. For cash that is decided it is the money part of the undo, and `award_fixed` is true, because the amounts of an undo never change.
The ruling splits the award goods first, up to the goods of the claim, then shipping, and passes both amounts to the one function that writes the undo of a claim (`UndoAsk`). The claim keeps what the buyer asked for, and `asked_value` too.
When the award is below the limit, `all_goods_undone` and `closes_goods` are false, whatever the amounts say, and the lines of M6 get `counts_as_undone` false. Otherwise an award that happens to equal the goods would take the sale off the sold count and void the referral reward.
`order` cuts an award that no longer fits, as today.

**What a claim reserves.** One function in `O/store/undo_input.go` and its twin in `fake/return.go`:

| Claim | Against a new return | Against goodwill | Against the decision of another claim |
|---|---|---|---|
| PENDING, APPROVED | yes | yes | yes |
| REJECTED with an open hold | yes | yes | no |
| REJECTED of a cash order that can still be disputed (`MayDispute`) | no | yes, the largest one | no |
| every other | no | no | no |

Last column: counting a held claim there would decide an approved return for 0. So the value of a rejected cash return can be given as goodwill again when the dispute is lost or the time to dispute is over.

**COD flag.** An order counts as settled when its cash was reported by today's rule, or when `ruled_at` lies in the window, whoever decided the undo; each order counts once. Limits stay. The time shown in the list is the later of `cash_reported_at` and `ruled_at`. A ruling raises the flag in its own transaction, as a report does.

## Transactions and locks

Order of locks in `order`: advisory lock of the seller's flag (only when a flag can be raised: a report, a ruling for the buyer) → order row → return row → undo row. Rows of `order_dispute_holds` are written only under the lock of the order row and need no lock of their own.

| Transaction | Steps |
|---|---|
| T1 `OpenDisputeHold` | lock order and return, read undo and holds; check order, buyer, `MayDispute`; insert the hold, or set `dispute_id` and `asked_at` of the unconfirmed one; answer `seller_id`, limit, fixed |
| T2 confirm | lock order, return, undo; find the open hold **by return_id**: not confirmed → write the `dispute_id` of the event, `confirmed_at`, version, event. None open: a closed row with this `dispute_id` and a version → done; closed by staff → open it again; no row → insert a confirmed one. Only for a claim in REJECTED or a cash in SELLER_OWES or SELLER_SAYS_PAID; for every other the event is read and nothing is held |
| T3 rule | flag lock if for the buyer; lock order, return, undo; a row of this `dispute_id` with the same or a higher version → done; a confirmed hold of another dispute → permanent error; the row of the table; close the hold, or insert a closed row when there was none; events; flag |
| T4 `CloseDisputeHold` | lock order and return; check; close with note and `dispute_until` |
| T5 cash moves | as today, plus: read the hold after the locks, refuse CLOSE_CASH, close the hold on CONFIRM_CASH, and check the sweep again |

- T2 opens a hold also on a released order. It holds nothing then, but the stage and the block of the deletion are true.
- **A trap.** `ApplyUndoAnswer` and `RetryUndo` lock only the undo. They need `Disputed` for the stage before and after. Read the hold with a statement of its own after the row lock: a subquery inside the locking SELECT still sees the older snapshot after a wait. T2 and T3 lock the undo too, so the value cannot change afterwards.
- `before` and `after` of a stage change carry their own `Disputed`, so that opening and closing are changes of stage.
- The consumer keeps the order `Processed`, change, `Seen`. The version in the hold row makes a repeat harmless, also between the two.
- `ErrUndoImpossible` becomes a permanent error. Today it is retried for ever and stops every dispute behind it.
- A move into or out of SELLER_OWES_RULED sets `next_ask_at` to now + 10 minutes. `UndoMoneyRepeated` then tells `payment` the state a second time, once. So one lost message does not leave a wallet held or free.

`CreateDispute` in `engagement`:

1. scope, then every check of the input: `order_id`, `return_id` (1 to 64 characters), reason 1 to 1000 characters after trim, at most 10 links of http or https with at most 500 characters, valid UTF-8 without NUL. A text that the database would refuse after the hold must fail here
2. an open dispute of this return by this buyer → `ALREADY_EXISTS`
3. make the dispute id; `OpenDisputeHold`, 2 seconds, one call instead of `GetOrder` and `GetReturnRequest`
4. one transaction: the dispute with seller, limit and fixed from the answer, version 1, and `DisputeChanged` OPEN with the key order id

| It stops | What is left | The next try |
|---|---|---|
| after the hold, before the answer | hold of d1, no dispute; the buyer reads "thử lại sau" | takes the hold over as d2 |
| before or in step 4 | the same | the same |
| after step 4, before the answer | hold and dispute d1, event on its way | step 2 answers `ALREADY_EXISTS` |
| the event is late | dispute d1, hold not confirmed | `ALREADY_EXISTS`; alert after 24 h |
| two tries at once | the hold names d2, the dispute is d1 | the event of d1 confirms by `return_id` and writes its id |

`ResolveDispute`: checks the award before the audit entry; one transaction for status, award, version + 1 and `DisputeChanged`. It does not call `order`. Key and aggregate id of the outbox row are the order id.

`payment`, one function `store.SetCashDebt(tx, undoID, state, now)`, under order lock → undo row → seller lock:

| Message | State that it reads |
|---|---|
| `UndoDecided` | SELLER_OWES_RULED when `stage` is that, else none |
| `UndoMoneyRepeated` | `money_state`. Never the stage of its body: that is the one of the decision |
| `UndoProgressed` | `money_state` |

- SELLER_OWES_RULED inserts the row with the `money` of `payment_undos`, unless `cash_state` is final or the row exists. CASH_DONE and CASH_CLOSED set `closed_at`. A closed row is never opened again, so messages out of order do no harm.
- It does not ask for the booking state: the seller owes the cash also when `payment` refused the undo. An undo without a seller or with money 0 opens no debt.
- Held = the held money of orders + the open debts. `Withdrawal` gets `HeldForRulings`, the sum of the open debts. In the query it is a scalar subquery beside `Fees`, because a join would multiply the rows per order. The answer: `held` = min(held, max(balance, 0)), `held_for_rulings` = min(debts, `held`).
- A pending payout is then refused at COMPLETED with `SELLER_BALANCE_SHORT`, as for every other hold. A plan fee may still use held money.
- New nightly rule `cash_debt`, subject `<order>/<undo>`: an open row with the amount of the undo exists exactly when `order` says SELLER_OWES_RULED. It reads the orders of the period and every order with an open debt. Repair: `RetryUndoBooking`, which sends the state again.

## Stages

`order` holds the table once (`O/store/stage.go`). A new first row: **a confirmed hold is open → IN_DISPUTE**, for a claim and for an undo. Every other row stays.

| Stage | `deadline_at` | Buyer | Seller | Staff |
|---|---|---|---|---|
| RETURN_REJECTED | as today, or `dispute_until` when later | DISPUTE while `MayDispute` | - | - |
| IN_DISPUTE, rejected claim | none | - | - | - |
| IN_DISPUTE, cash owed | none | CONFIRM_CASH | REPORT_CASH_PAID | - |
| IN_DISPUTE, cash reported | none | CONFIRM_CASH | - | - |
| SELLER_OWES_CASH | `dispute_from` | CONFIRM_CASH; DISPUTE while `MayDispute` | REPORT_CASH_PAID | `return.decide`: CLOSE_CASH without an open hold |
| SELLER_SAYS_PAID | 7 days after the report, or `dispute_until` when later | CONFIRM_CASH; DISPUTE while `MayDispute` | - | - |
| SELLER_OWES_RULED | none | CONFIRM_CASH | - | `return.decide`: CLOSE_CASH |
| any stage with an unconfirmed hold of 24 h | of the stage | of the stage | of the stage | `dispute.decide`: CLOSE_DISPUTE_HOLD |
| every other | as today | as today | as today | as today |

`stage_at` of IN_DISPUTE is `confirmed_at`. Before M7 DISPUTE "may be accepted where it is not offered"; now the two differ only in the first minute after a try.

**Queue IN_DISPUTE**: all open holds by `opened_at`, permission `dispute.view`. `late` when the hold is older than 5 days, or not confirmed for 24 hours. The row id is the `return_id`. A holder of `dispute.view` reads undos like other staff, without the note that the buyer typed.
This is the queue of disputes by age. `engagement` keeps its list by status and gets no second queue and no metric of its own.

## Notices

`notification` reads only `order.events` for disputes, as since M5. `engagement` knows neither the amounts nor an erased account, and a ruling is told only after it was applied.
Whoever acted and whoever is erased hears nothing (`tell`). First row that matches, before the table of M5:

| Event | Case | Buyer | Seller |
|---|---|---|---|
| `ReturnChanged` | stage IN_DISPUTE | - | 130: amount = `refund_amount`; `order_money_held` when `payment_method` is neither COD nor NOT_NEEDED |
| | `previous_stage` IN_DISPUTE, stage RETURN_REJECTED | 135 | 136 |
| `UndoDecided` | actor DISPUTE, stage REFUND_BOOKING | 131 | 132; not 106 and 107 |
| | actor DISPUTE, stage SELLER_OWES_RULED | 133 with xu | 134 |
| `UndoProgressed` | stage IN_DISPUTE | - | 130: amount = `money`, without `order_money_held` |
| | stage SELLER_OWES_RULED | 133 without xu: they came back with the decision | 134 |
| | actor DISPUTE, stage UNDO_DONE or CASH_CLOSED | 135 | 136; not 114 and 115 |
| | actor DISPUTE, stage SELLER_OWES_CASH | 135 with the amount | 136 with the amount |
| | `previous_stage` IN_DISPUTE, actor BUYER, stage UNDO_DONE | - | 137 |
| | `previous_stage` IN_DISPUTE, every other | - | - |

- The buyer gets no notice that his dispute was opened: he clicked. He reads the stage.
- A notification that does not know IN_DISPUTE yet tells nobody and marks the event as read (`knownStage`), so it starts before `order`.
- A repeated event is stopped by its event id. None of the codes needs a mark per undo.

## Words

`undoStage` IN_DISPUTE: "Đang khiếu nại", tone `warning`. Sentences; the changed ones replace those of M5:

| Stage | Buyer | Seller | Staff |
|---|---|---|---|
| IN_DISPUTE | Agora đang xem xét khiếu nại của bạn về khoản {disputed}. | Người mua khiếu nại về khoản {disputed}. Agora đang xem xét. | Có khiếu nại về khoản {disputed}, đang chờ phán quyết. |
| SELLER_OWES_RULED, changed | Agora yêu cầu người bán trả bạn {money} tiền mặt. Khi đã nhận đủ, hãy bấm "Đã nhận tiền". | Agora yêu cầu bạn trả {money} tiền mặt cho người mua. Ví của bạn bị giữ tới {money} đến khi người mua xác nhận đã nhận. | as today |

`{disputed}` is `asked` without an undo and `money` with one. "Giữ tới" stays true when the wallet has less than the cash.

| `undoFact` | Reader, when | Text |
|---|---|---|
| DISPUTE_CASH_REPORTED | all; `cash_reported` | Người bán báo đã trả {money}. |
| ORDER_MONEY_HELD | seller; IN_DISPUTE and channel PROVIDER | Tiền của đơn này được giữ đến khi có kết quả. |
| AWARDED_PART | all; `awarded_value` above 0 and below `asked` | Yêu cầu {asked}, Agora chấp nhận {awarded} theo phán quyết. |
| LESS_THAN_ASKED, changed | not when `awarded_value` is above 0 and the refund gives at least that | as today |
| DISPUTE_UNCONFIRMED | staff; `dispute_unconfirmed` | Đã giữ tiền nhưng chưa có khiếu nại nào được lưu. |
| XU_COMING, changed | also in IN_DISPUTE; the range of numbers leaves 20 out | as today |

| Set | Text |
|---|---|
| `undoQueue` IN_DISPUTE | Đang khiếu nại |
| `undoAction` CLOSE_DISPUTE_HOLD | Đóng khoản giữ |

| Code | Title | Body |
|---|---|---|
| 130 | Người mua khiếu nại lên Agora | Đơn {orderId}: người mua khiếu nại về khoản {amount}. Agora đang xem xét.{orderMoneyHeld} |
| 131 | Agora chấp nhận khiếu nại của bạn | Đơn {orderId} được chấp nhận hoàn {parts} theo phán quyết. |
| 132 | Agora chấp nhận khiếu nại của người mua | Đơn {orderId}: người mua sẽ được hoàn {amount} theo phán quyết. |
| 133 | Người bán phải trả bạn tiền mặt | Đơn {orderId}: Agora yêu cầu người bán trả bạn {amount}. Khi đã nhận đủ, hãy bấm "Đã nhận tiền".{xuBack} |
| 134 | Bạn phải trả tiền mặt theo phán quyết | Đơn {orderId}: hãy trả {amount} cho người mua. Ví của bạn bị giữ tới {amount} đến khi người mua xác nhận đã nhận. |
| 135 | Khiếu nại không được chấp nhận | Đơn {orderId}: Agora đã xem xét và không chấp nhận khiếu nại của bạn.{sellerStillOwes} |
| 136 | Khiếu nại của người mua đã kết thúc | Đơn {orderId}: Agora không chấp nhận khiếu nại của người mua.{youStillOwe} |
| 137 | Người mua đã xác nhận nhận tiền | Đơn {orderId}: người mua xác nhận đã nhận {amount}. Tiền không còn bị giữ vì khiếu nại này. |

Phrases, each empty without its value: `{orderMoneyHeld}` " Tiền của đơn này được giữ đến khi có kết quả.", `{sellerStillOwes}` " Người bán vẫn cần trả bạn {amount} tiền mặt.", `{youStillOwe}` " Bạn vẫn cần trả {amount} tiền mặt cho người mua."

English texts say the same with the same placeholders.

Refusals:

| Domain, reason | Code | Reader | Text |
|---|---|---|---|
| order `DISPUTE_NOT_ALLOWED`, `DISPUTE_OPEN` | FailedPrecondition, AlreadyExists | none: engagement answers with its own | - |
| order `DISPUTE_HOLD_NOT_CLOSABLE` | FailedPrecondition | admin | Chỉ đóng được khoản giữ chưa có khiếu nại sau 24 giờ. Hãy tải lại trang. |
| engagement `DISPUTE_NOT_ALLOWED` | FailedPrecondition | buyer | Khoản này không còn khiếu nại được. Hãy tải lại trang để xem trạng thái mới. |
| engagement `DISPUTE_OPEN` | AlreadyExists | buyer | Khoản này đã có khiếu nại đang xử lý. |
| engagement `AWARD_INVALID`, metadata `award_limit`, `award_fixed` | InvalidArgument | admin | Số tiền phải từ 1đ đến {limit}.; when fixed: Khoản tiền mặt này chỉ xử được trọn {limit}. |

`V/undos.ts`: `ViewUndo` gets `cashReported`, `awarded`, `disputeId`, `disputeOpenedAt`, `disputeUnconfirmed`. `V/disputes.ts`: `ViewDispute` gets `awardedValue`, `awardLimit`, `awardFixed`. `V/notifications.ts`: `ViewNoticeParams.orderMoneyHeld`.

## Pages

| Page | What changes |
|---|---|
| buyer, order, tab "Hoàn và trả" | DISPUTE and CONFIRM_CASH only from `allowed_actions`; `isOpenDispute` and the local list of created disputes go. The list of disputes stays as history below the cards, decides nothing, and is not drawn when it is empty. The form keeps its limit of 1000 characters |
| seller, order, tab "Hoàn và trả" | the card reads the new stage; no new button. The typed complaint of the buyer is not shown |
| seller, wallet | below "Đang giữ", when above 0: "Trong đó {tiền} chờ bạn trả tiền mặt theo phán quyết." The fixed sentence becomes "Tiền của đơn hàng được giữ đến khi đơn hoàn tất, hết hạn trả hàng và không còn khiếu nại." |
| admin `/admin/undos` | opens with `dispute.view` too. New tab "Đang khiếu nại" with age and "Quá hạn". Each row links to `/admin/disputes?dispute=<id>`; an unconfirmed one shows the fact and, with `dispute.decide`, "Đóng khoản giữ" with a note of 1 to 500 characters |
| admin `/admin/disputes` | each row shows its age. The open dispute shows the card of its return (`ListOrderUndos`, reader staff) above the form. The form gets "Số tiền người mua được nhận", filled with `award_limit`, and as plain text when `award_fixed`. The field "Ghi chú xử lý" says that the buyer reads it |

Confirmation before a ruling for the buyer: "Xác nhận người mua thắng và được nhận {số tiền}? Đơn trả trực tuyến sẽ được hoàn tiền. Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua xác nhận." It replaces the present text, which says that nothing is refunded on a cash order.

## Queries and their indexes

| Query | Index |
|---|---|
| release of completed orders, list and mark: `AND NOT EXISTS (SELECT 1 FROM order_dispute_holds h WHERE h.order_id = o.id AND (h.closed_at IS NULL OR h.dispute_until > $1))` in `noOpenReturnSQL` | `order_dispute_holds_order_idx` |
| reported cash of day 7: `money_state = 'seller_says_paid'` as a literal, no longer `$1`, and the same NOT EXISTS with `h.order_id = u.order_id AND h.return_id = u.return_id` | `order_undos_reported_idx`, `order_dispute_holds_order_idx` |
| queue and its count | `order_dispute_holds_queue_idx` |
| holds of one order or of a page of orders, one more fixed query in `ReadUndoInput` and `ReadUndoInputs` | `order_dispute_holds_order_idx` |
| obligations: a return counts when it has an open hold, for both sides and whatever the status of the order | `order_dispute_holds_open_key` |
| gauge, every scrape | `order_dispute_holds_queue_idx` |
| open debts of a seller | `cash_debts_open_idx` |
| open dispute of a return | `uq_disputes_open_return` |

The plan tests of `order` (`index_plan_pg_test.go`, `TestTheQueuesReadOnlyTheirIndexes`) get a row for each of the first three, with a generic plan. In the sweep the condition stands in SQL, because 100 held rows would fill every batch, and again under the order lock, because a hold may open between list and move.

## Alerts

One gauge of `order`, `order.dispute_holds{state}` (exported as `marketplace_order_dispute_holds`), registered in `O/store/dispute_metrics.go`. It writes 0 too. The limits are the constants of the queue.

| Alert | Expression | `for` | Severity | Meaning and first step |
|---|---|---|---|---|
| `DisputeTooOld` | `max by (exported_job) (marketplace_order_dispute_holds{state="old"}) > 0` | 5m | warning | an open hold is older than 5 days: staff have not ruled, or a ruling was not applied. Queue "Đang khiếu nại"; when the dispute is closed there, look at `engagement.events.order.dlq` |
| `DisputeHoldUnconfirmed` | the same with `state="unconfirmed"` | 5m | warning | no dispute was announced for 24 h. First the lag of the group `order.dispute` and parked outbox rows of `engagement`; only then close the hold |

`old` counts every open hold, also one whose ruling could not be calculated. A metric of `engagement` would fall silent exactly then, because the dispute is closed there.
Both rules stand in `alerts.yml` and in `alerts.yaml`, with a promtool test and a row in `docs/runbooks/alerts.md`.

## Account deletion and erasure

- An open hold counts in `open_returns` for buyer and seller, each return once. The reason OPEN_RETURNS and its words fit, so `identity` and the apps do not change.
- A seller can be erased after a rejection and before the dispute. The ruling then works: the debt holds what is left in the wallet, the erased side gets no notice, and staff end the cash with CLOSE_CASH.
- `EraseUser` of `order` masks `close_note` on holds of orders of the user.

## Red tests and e2e

The two that must be red before the code, both in Postgres with a fixed clock:

| Test | Shows |
|---|---|
| `TestAnOpenDisputeStopsTheRelease` (`O/store/dispute_hold_pg_test.go`) | a completed online order, window over, rejection 8 days old, disputed on day 6: not released until the dispute ends |
| `TestARulingAfterDaySevenStillChangesTheCash` (the same file) | cash reported, disputed on day 6, sweep on day 8, ruling for the buyer on day 9: SELLER_OWES_RULED |

On `dev` a dispute is possible at once after a rejection and after "Đã trả". Day 7, the 24 hours and the release cannot be seen there, because a fresh rejection or report stops the release anyway. New feature `e2e/tests/e2e/features/order/dispute_holds.feature`, data through the API:

| Scenario | Shows |
|---|---|
| Disputes: A rejected return is disputed and a part is awarded | IN_DISPUTE for both, no dispute button, notice 130, queue row, ruling with a part, AWARDED_PART, notices 131 and 132 |
| Disputes: A ruling on reported cash holds the wallet until the buyer confirms | SELLER_OWES_RULED, `held_for_rulings` above 0 and the line in the wallet, 133 and 134; 0 after the confirmation |
| Disputes: A lost dispute ends the cash and cannot be repeated | UNDO_DONE, 135 and 136, a second `CreateDispute` is refused |
| Disputes: An open dispute stops both account deletions | OPEN_RETURNS for buyer and seller |
| Disputes: A dispute needs a return | INVALID_ARGUMENT, nothing is held |

`security/dispute_access.feature` must send a return of the order, or it gets 400 and not 404.

## Release

One release: `payment` and `notification` first, then `order`, then `engagement`, then `gateway` and the apps. An `engagement` before `order` gets UNIMPLEMENTED and refuses disputes; an `order` before the other two sends a stage that they pass over in silence. A ruling made while the old `engagement` runs beside the new `order` has no reader: staff do not rule during the release. Faults are fixed forward.

## Seams with M6 and M8

- M6 merges first. M7 then takes `main` in: its migration gets the next number, `award_limit` and the ruling use the goods and shipping that M6 computes, `counts_as_undone` is false below the limit, and a held claim counts as open in the unit rule.
- A ruling stays one function. M6 gives it lines, M7 the award; both are fields of `UndoAsk`.
- M6 does not touch `returns_closed.go`, `CanEscalate`, DISPUTE or `RuleReturn` beyond the call of that function.
- M8 only calls `queryFunds`. Its payouts get the hold without a line.
- The delta blocks of "An order names the stage…", "Staff read their work from queues" and "Every stage has words for each reader" may be changed by M6 too. Whoever archives second copies the then present text again.

## Decisions

1. **The hold counts from its opening, the stage from its confirmation.** The money must be safe before the dispute exists; people read only what exists.
2. **The seven days are given back as a date on the closed hold** and not as a column of the claim or the undo: one place for four readers, and no change of the column lists that M6 edits.
3. **The plan says that `notification` reads `DisputeChanged`** (section 8). It does not; ADR-0029 as built already says that `order` tells the stage.
4. **The plan gives `UndoProgressed` a field `cash_debt`.** `money` and `money_state` say it.
5. **The plan says a ruling is two transactions today** (section 6.1, ADR-0029). `RuleReturn` is one since M2. What was missing is the cash, the hold and the award.
6. **The plan calls SELLER_OWES_RULED a stage of M7.** It exists since M5 as 12, with words and a queue and without notices.
7. **"{số} của đơn đang tạm giữ"**: `order` does not know the amount in the wallet. The text names no number and stands only for an order paid online.
8. **"{tiền} trong ví bị giữ"** is not true for a smaller wallet. The text says "tới {tiền}".
9. **The plan keeps the value of every rejected claim reserved while it can be disputed.** For cash orders this is built. For orders paid online only an open hold reserves, as `order-dispute-refund` has it today: a seller who rejects may settle with a goodwill refund at once.
10. **The metric of age is in `order`** and not in `engagement` (see "Alerts").
11. **The release of a cancelled order ignores holds**, as the plan says; by the code it cannot have one.
12. **Nothing left after a ruling** closes the hold before the record goes to the DLQ. Today it only goes to the DLQ, which would now freeze the money.
13. **The limits of 7 days, 3 days, 24 hours and 5 days stay constants.** A setting only for a test would be a second truth.
14. **The admin app keeps its copy of the steps of a dispute** (OPEN, INVESTIGATING). It goes with the service cases (N-43). The copies about what can be disputed go now.

## Owner questions

| # | Question | Default in this design | Alternative |
|---|---|---|---|
| Q1 | May a buyer dispute the same return again after Agora ruled or rejected the dispute? | No. Only when the seller later reports cash as paid, he may object to that once more | Yes, while the time to dispute runs, as today; then the seller's money can be held again and again |
| Q2 | May a seller give a goodwill refund out of a cash return that he rejected, while the buyer can still dispute it? | No, only after the time is over or the dispute is lost | Yes, at once; a later ruling then gives only the rest |
| Q3 | The buyer confirms the cash while his dispute is open. Is the seller's money free at once? | Yes; staff only close the dispute | No, only when staff close the dispute |
| Q4 | May the fee of a seller plan be taken from money that is held for a ruling? | Yes, as for all held money today | No; the plan cannot be paid until the cash is settled |
| Q5 | Does the seller read what the buyer wrote in the dispute? | No, only that there is a dispute and its amount, until cases get a conversation (N-43) | Yes, on his order page |
