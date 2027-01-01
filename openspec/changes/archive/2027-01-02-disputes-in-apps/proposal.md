## Why

The buyer app decides by its own list of disputes whether a dispute may be opened, and the seller app says nothing when one is. Staff rule without seeing the refund, cannot award a part, and read a confirmation that is wrong for cash. Nobody in the admin app sees which dispute holds money the longest, and nobody is warned.
This is the part of step M7 of `plans/money-flows/plan.md` that people see, with the alerts and the e2e scenarios of the whole step.

initiative: money-flows

## What Changes

- Buyer: the dispute button follows `allowed_actions` and nothing else. The list of disputes becomes a history that is not drawn when it is empty. A try that failed can be repeated in the same form.
- Seller: the card shows that a return is disputed, for which amount, and that the cash can still be reported. The wallet page names the part of the held money that waits for a ruled cash, and both texts about held money name disputes too.
- Admin, `/admin/undos`: opens with `dispute.view` as well, has the queue "Đang khiếu nại" by age with a link to the case, and "Đóng khoản giữ" for a hold whose dispute was never announced. Before the close the page looks for the dispute itself and refuses when there is one or when it cannot tell.
- Admin, `/admin/disputes`: shows the age of each open dispute, the card of the disputed return, and a field for the amount that is awarded. The confirmation says what happens to online and to cash orders. When the buyer confirmed the cash meanwhile, the form says so and offers only the end of the case. A ruling is given in the opened dispute, no longer in a row of the list.
- Alerts `DisputeTooOld` and `DisputeHoldUnconfirmed` with their runbook.
- e2e: the feature `order/dispute_holds.feature` for the whole step. Scenarios that open a dispute end it again.

## Capabilities

### New Capabilities
- `dispute-screens`: what buyer and seller read while a dispute holds money, and the journeys of the step through all services.
- `dispute-alerts`: the two alerts about disputes that wait.

### Modified Capabilities
- `dispute-cases-ui`: the button, the history, the age, the award and the card of the return.
- `undo-screens`: the queue of disputes and the closing of a hold on the work page.
- `admin-area-navigation`, `customer-care-admin-ui`: `dispute.view` opens the work page.

## Impact

`apps/buyer`, `apps/seller`, `apps/admin`, `e2e`, `infra/observability`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/alerts.md`. No service, no proto, no migration, no new word of a stage, a notice or an action: those come from `dispute-contract`.

## Non-goals

- Stages, notices, golden files and their words (`dispute-contract`); holds, rulings, debts, sending of notices (the service changes of the step).
- Removing `DisputeResolved`, `can_escalate` and the field `defendant_id` from the contract, and the source test against rules of the apps about a dispute (`disputes-removals`).
- Evidence, a conversation, an internal note of staff, and the steps of a dispute from the server (N-43).
- The return form and returns by line (M6); payouts, corrections and debts on the finance pages (M8).

## Non-functional requirements

- The page of a dispute makes one call more than today (`ListOrderUndos`), only when a dispute is opened. Closing a hold reads the disputes of one order twice; the work page reads none for its rows. The order page of the buyer and of the seller makes no call more.
- Every changed view passes the axe check in its normal, failed and open-dialog state, and has no horizontal scroll at 375 px.
- The order page of the buyer is complete for the refund when `engagement` is down; the dispute page can rule when `order` is down.

## Data classification

personal data: the complaint of the buyer and the note of staff are shown where they are shown today, to the buyer and to staff. The seller reads neither. The note for closing a hold is typed by staff, goes to `order` and is not shown again. Queue, alerts and runbook hold ids of orders, returns and disputes, and no id of a person.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of the seller | Tampering: staff award more than the claim through a changed form | The app checks 1 to `award_limit`; `engagement` checks again and `order` cuts |
| A ruling | Elevation of privilege: a member without `dispute.decide` calls the server action | Both actions ask `requirePermission("dispute.decide")` before a call, and `order` and `engagement` ask again |
| A hold | Repudiation: a hold is closed and nobody knows why | A note is required; `order` audits first |
| A hold | Tampering: staff free the money of a dispute that is stored but was not announced | The dialog and the action read the disputes of the order; an open one or a failed read stops the close |
| Complaint of the buyer | Information disclosure: the seller reads it on his order page | The seller app makes no call about disputes; a test reads its source |
| Dispute page | Information disclosure: typed text becomes markup or a script link | Text is rendered as text, links only with http or https, as today |

## Rollout and rollback

The three app lanes are built on the commit of `dispute-contract`, beside the services. The apps go out last in the release of the step. The e2e lane runs on `dev` after everything is merged. A fault is fixed forward; there is no production and no real data.
