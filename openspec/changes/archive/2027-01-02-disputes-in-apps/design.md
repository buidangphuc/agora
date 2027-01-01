# Tech design: disputes-in-apps

Checked against `main` at `0b4efec27` on 2027-01-01. The design of `dispute-contract` binds: stages, allowed actions, rulings, notices and words stand there and are not repeated. This file says what the pages, the alerts and the e2e suite do with them.
`B` = `apps/buyer/src`, `S` = `apps/seller/src`, `A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`, `T` = `e2e/tests/e2e`.

## 1. Lanes

| Lane | Owns | Needs | Also changed by M6 or M8 | How the conflict stays small |
|---|---|---|---|---|
| buyer | `apps/buyer/**` | `dispute-contract` | M6: return form, card and `UndoSection.tsx` | M7 deletes lines in `UndoSection.tsx` and adds none beside them; the rest is in `features/dispute/**` |
| seller | `apps/seller/**` | `dispute-contract` | M6: `SellerReturns.tsx`; M8: wallet page, `lib/gateway/payment.ts`, `features/seller/actions.ts` | no change of `SellerReturns.tsx`, only of its test; one line and one sentence on the wallet page, one field in the gateway view, one text |
| admin | `apps/admin/**` | `dispute-contract` | M6: view of a return; M8: finance pages, `domain/areas.ts` | new file `CloseHoldControl.tsx`; one value in `areas.ts`; finance pages untouched, but for one line on `/admin/wallets` when M8 is merged first (section 8) |
| e2e and infra | `e2e/**`, `infra/observability/**`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/alerts.md` | everything of the step but the removals | M6, M8: `prm_rma_support.py`, `seller_wallet_page.py`, `alerts.yml` | new files for feature, steps, support and alert test; the rules stand in their own group at the end |

The alerts need only the name of the gauge, so their part of the last lane can be built at any time. The three app lanes share no file. Each writes the README and `FEATURES.yaml` of its app.

**Constraints, ticked in review**

- [ ] HC-1 (ADR-0029): no app derives from a dispute, a status or a date whether something is allowed. Two exceptions, both in the admin app, both until N-43: the list of steps of a dispute, and the check before a hold is closed. `order` cannot make that check, because it does not know which disputes are stored.
- [ ] HC-2 (FE-0007, FE-0010): pages and actions read, views render from props, only server code reaches the gateway.
- [ ] HC-3 (FE-0008): one `useAsyncAction` for each act.
- [ ] HC-4: no text about a stage, a fact, a notice or an action is written in an app. The texts of pages and forms in this file are the only new ones.

## 2. Buyer

`/account/orders/[id]`, tab "Trả hàng / Hoàn tiền":

| Block | Today | New |
|---|---|---|
| dispute button | DISPUTE allowed and no open dispute of the return in the own list | DISPUTE allowed |
| title and text of button and form | by the stage (`claimOf`) | the same. IN_DISPUTE never offers DISPUTE, so it needs no case |
| "Đã nhận tiền" | CONFIRM_CASH allowed | the same, now also in IN_DISPUTE |
| list "Khiếu nại" | server list and the ones created on this page | server list only; nothing is drawn when it is empty; a failed read says so |

What one click does:

| Answer of `CreateDispute` | The buyer reads | Form | Page |
|---|---|---|---|
| OK | toast "Đã gửi khiếu nại lên Agora." | closes | read again: the history has "Đang chờ xử lý"; the card turns to "Đang khiếu nại" when the announcement reached `order`, some seconds later |
| `FAILED_PRECONDITION` DISPUTE_NOT_ALLOWED | Khoản này không còn khiếu nại được. Hãy tải lại trang để xem trạng thái mới. | stays | read again |
| `ALREADY_EXISTS` DISPUTE_OPEN | Khoản này đã có khiếu nại đang xử lý. | stays | read again |
| `NOT_FOUND`, `PERMISSION_DENIED`, `INVALID_ARGUMENT` | the texts of today | stays | read again |
| `UNAVAILABLE`, no answer in 5 s | Không gửi được khiếu nại. Vui lòng thử lại sau. | stays, with the typed reason | read again |

- After an outage the money may be held without a dispute, and for a minute DISPUTE is not offered. The form is already open and does not ask the list again, so the buyer can send at once, and the server takes the hold over. Who closes the form finds the button again after a minute.
- When the answer was lost but the dispute was stored, the second try reads "đã có khiếu nại đang xử lý", and the page below shows it.
- `createDispute` sends the order, the return and the reason. `defendant_id` is not read any more, so `sellerId` goes from `UndoSection`, the form, the action and the gateway file.
- The code of the answer is enough to choose the text: each has one reason.

Files: `[DEL]` `B/features/dispute/domain/allowedActions.ts` with its test. `[MOD]` `B/features/order/{UndoSection,OrderDetailView}.tsx`, `B/features/dispute/{EscalateDisputeModal,OrderDisputeList}.tsx`, `B/features/dispute/actions.ts`, `B/lib/gateway/disputes.ts`, their tests, and `B/features/order/refusals.contract.test.ts`: the rows DISPUTE_* of `engagement` are read through `createDisputeAction`, the others through `createReviewAction`. The two rows come with the lane of `engagement`; the test is green without them.

## 3. Seller

- `SellerReturns` takes badge, sentence, facts and "Đã trả" from the card and from `allowed_actions`. Nothing is added; the tests get the stage.
- "Tiền của đơn này được giữ đến khi có kết quả." comes from the card words and stands exactly when the answer has `orderMoneyHeld`. The page does not look at the payment method or at the release of the order.
- Wallet page, below the three numbers:

| When | Text |
|---|---|
| `heldForRulings` above 0 | Trong đó {tiền} chờ bạn trả tiền mặt theo phán quyết. |
| always | Tiền của đơn hàng được giữ đến khi đơn hoàn tất, hết hạn trả hàng và không còn khiếu nại. |

- The first line stands before the second, directly under "Đang giữ", so that "trong đó" refers to this number. Without a value it is not drawn, never "0đ".
- A payout refused with `FUNDS_ON_HOLD`: "Số tiền này đang được giữ nên chưa thể rút. Xem lý do ở mục Đang giữ." Today the text names only the return window, which is wrong for a dispute and for a ruled cash.
- `ViewWalletBalance.heldForRulings`, in `getWalletBalance` and its empty answer.

Files: `[MOD]` `S/app/seller/wallet/page.tsx`, `S/lib/gateway/payment.ts`, `S/features/seller/actions.ts`, tests of these and `SellerReturns.test.tsx`; the mocks of the balance in `accounts.test.tsx`, `payoutHistory.test.tsx` and `wallet.test.tsx`.

## 4. Admin

### `/admin/undos`

| What | How |
|---|---|
| opens with | `return.view`, `refund.view` or `dispute.view`, in `areas.ts` and in the page |
| tabs | those that the answer counts for the member; "Đang khiếu nại (3, lâu nhất 6 ngày)" comes from `queueTab` without a change |
| row, dispute announced | link "Xem khiếu nại" to `/admin/disputes?dispute=<disputeId>` |
| row, `disputeUnconfirmed` | no link in the row: after a second try the id of the hold can be one that was never stored. The fact "Đã giữ tiền nhưng chưa nhận được thông báo về khiếu nại." comes from the card words. A dispute may be stored all the same; the dialog below finds it by the return |
| "Đóng khoản giữ" | `CLOSE_DISPUTE_HOLD` in the answer and `dispute.decide` |

`UndoRights` gets `canCloseHold`. `offeredActions` chooses the right by action: RETRY_BOOKING `canRetry`, CLOSE_DISPUTE_HOLD `canCloseHold`, the others `canDecide`. The order page and `/admin/returns` pass it too, because they draw the same controls. Who may see the cards on the order page does not change.

`CloseHoldControl` is built as `CloseCashControl`, with one read before the note. "Đóng khoản giữ" opens the dialog, and the dialog asks `findDisputeOfHoldAction(orderId, returnId)`, which needs `dispute.decide` and reads `ListOrderDisputes` of the order:

| Answer | The dialog shows | Close |
|---|---|---|
| not there yet | "Đang kiểm tra khiếu nại của đơn này." | not offered |
| a dispute of this return is OPEN or INVESTIGATING | "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ." and the link "Xem khiếu nại" to this dispute | not offered |
| none of this return is open | description, note and "Xác nhận" | offered |
| the read fails, is refused or takes over 5 s | "Chưa kiểm tra được khiếu nại. Hãy thử lại." and "Thử lại" | not offered |

- `closeDisputeHoldAction(orderId, returnId, note)` reads the disputes again before it calls `CloseDisputeHold`. A dispute that is open by then, or a read that fails, gives the same text and no call. So a dialog that stood open for an hour, or a call past the page, closes nothing that it should not.
- Disputes of another return of the order do not count. The seller's `ListOrderDisputes` is not touched: the admin app asks as staff with `dispute.view`, which the group form ticks along with `dispute.decide`.
- The page itself asks nothing for its rows. The read runs when somebody opens the dialog, as `useQuote` does for the amounts.

| Part | Text |
|---|---|
| title and button | "Đóng khoản giữ" from `undoAction` |
| description | Chưa thấy khiếu nại nào đang mở cho yêu cầu này. Tiền của người bán không còn bị giữ vì khoản này, và người mua có lại thời gian khiếu nại còn dư. |
| field | Ghi chú, 1 to 500 characters, the texts of `cashNoteError` |
| success | Đã đóng khoản giữ. |
| `DISPUTE_HOLD_NOT_CLOSABLE` | Chỉ đóng được khoản giữ chưa có khiếu nại sau 24 giờ. Hãy tải lại trang. |
| no right, not found | Bạn không có quyền thực hiện thao tác này.; Không tìm thấy khoản giữ này. |
| unavailable | the text of "Ghi sổ lại" for the same case |

A refusal stands in the dialog and as a toast, and the lists are read again after every answer.

### `/admin/disputes`

Order of the blocks in the opened dispute: head (order, parties, time, age, status, ruling), complaint and links, **card of the return**, form.

| Block | How |
|---|---|
| age | "Chờ {tuổi}" beside the time, for OPEN and INVESTIGATING, from `createdAt` with `ageText` of the work page. The page hands over `now`: the panel is a client component, and a clock of its own would differ between server and browser. No mark "Quá hạn" here: the limit of 5 days belongs to `order`, and the queue shows it |
| card | the page reads `listOrderUndos(orderId)` after `getDispute`, and takes the undo with the `returnId` of the dispute. `UndoCard`, reader staff, method UNSPECIFIED, no buttons: actions on a refund stay on the work page |
| card, read failed | "Chưa tải được phần hoàn và trả." with "Thử lại"; the form stays complete, because a ruling needs only `engagement` |
| form, the cash is settled: the undo of the return reads UNDO_DONE while the dispute is OPEN or INVESTIGATING | "Người mua đã xác nhận nhận tiền. Chỉ còn việc đóng khiếu nại.", the note and only "Từ chối": no step, no ruling, no amount |
| row of the list | the steps as today, but "Giải quyết" is a link that opens the dispute. Ruling and amount are asked only there, below the card |
| note | label "Ghi chú xử lý", help "Người mua đọc được ghi chú này." |
| ruling | as today |
| amount, with "Người mua thắng" | field "Số tiền người mua được nhận", filled with `awardLimit`, help "Gồm tiền và xu, nhiều nhất {limit}."; with `awardFixed` only the text "Số tiền người mua được nhận: {limit}" |
| confirmation | the text of the contract design with the amount. When the amount is `awardLimit` and not fixed it ends with "Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết." |

| Case | The member reads | State |
|---|---|---|
| amount empty, not whole, below 1, above the limit | Số tiền phải từ 1đ đến {limit}. | no call; the typed value stays |
| `INVALID_ARGUMENT` AWARD_INVALID | the same with the limit of the answer; with `award_fixed` "Khoản tiền mặt này chỉ xử được trọn {limit}." | the dispute keeps its status |
| other `INVALID_ARGUMENT`, `FAILED_PRECONDITION` | Không thể chuyển khiếu nại sang trạng thái này. | the same |
| `UNAVAILABLE`, timeout | the texts of today | the same |

- **Why UNDO_DONE is enough.** A dispute is opened on a rejection or on cash. While it is open nothing else ends the refund: the sweep and CLOSE_CASH wait. Only the buyer who confirms the cash does. The app reads the stage of `order` and no state of the cash. When he confirms after the form was opened, a ruling still changes nothing in `order`, as the table of rulings says.
- The list gets no mark for such a dispute: it would need one read of `order` for each row. The age keeps it on top of the list, which is oldest first.
- The amount is a whole number without separators, as in the form for a goodwill refund. It is sent as `awarded_value`; every other action sends 0.
- After a ruling the page is opened again. The card may still say "Đang khiếu nại" for some seconds: the ruling is stored in `engagement` and `order` applies it from the event. The dispute itself says "Đã giải quyết".
- `needsRuling` goes: every dispute has a return. `allowedDisputeActions` stays.
- `listOrderUndos` answers `dispute.view` since this step, so a member of customer care reads the card without `return.view`. The note that the buyer typed at the return is then missing from it.

Files: `[NEW]` `A/features/undos/{CloseHoldControl.tsx,useHeldDispute.ts}`, `A/features/dispute/domain/award.ts` with its test (parse and check an amount, and whether it is the whole). `allowedDisputeActions(dispute, settled)` gives only `reject` for a settled one. `lib/gateway/disputes.ts` gets `listOrderDisputes`. `[MOD]` `A/domain/areas.ts`, `A/app/admin/{undos,disputes,returns}/page.tsx`, `A/app/admin/orders/[orderId]/page.tsx`, `A/features/undos/{UndoControls,UndoWorkView,OrderUndoSection,actions}`, `A/features/orders/{OrderDetailView,ReturnQueueView}.tsx` (the right is passed on), `A/features/admin/DisputeCasesPanel.tsx`, `A/features/dispute/{actions.ts,domain/allowedActions.ts}`, `A/lib/gateway/{disputes,undos}.ts`.
`refusals.contract.test.ts` gets `order/DISPUTE_HOLD_NOT_CLOSABLE` and `engagement/AWARD_INVALID`. Its first test asks today for an exact set of domains and would be red until the row of `engagement` is merged; it becomes "every domain of the table has a handler".

## 5. Alerts

New last group in `infra/observability/prometheus/rules/alerts.yml`, copied to `alerts.yaml`:

```yaml
  - name: marketplace-dispute
    rules:
      - alert: DisputeTooOld
        expr: max by (exported_job) (marketplace_order_dispute_holds{state="old"}) > 0
        for: 5m
        labels: { severity: warning, service: "{{ $labels.exported_job }}" }
        annotations:
          summary: "{{ $labels.exported_job }} holds money for {{ $value }} dispute(s) that are older than 5 days"
          runbook: docs/runbooks/alerts.md
      - alert: DisputeHoldUnconfirmed
        expr: max by (exported_job) (marketplace_order_dispute_holds{state="unconfirmed"}) > 0
        for: 5m
        labels: { severity: warning, service: "{{ $labels.exported_job }}" }
        annotations:
          summary: "{{ $labels.exported_job }} has held money for {{ $value }} return(s) for 24 hours without news of a dispute"
          runbook: docs/runbooks/alerts.md
```

Runbook, one row each in the table and one section each:

| Section | Steps |
|---|---|
| `DisputeTooOld` | 1. Work page, queue "Đang khiếu nại": the oldest row and its dispute. 2. The dispute is open: staff rule or reject it. 3. It is closed there but the row stays: the ruling was not applied. Read the lag of the group `order.dispute`, then the header `dlq-error` in `engagement.events.order.dlq`. Leave the value unprinted. 4. The reason says that the ruling waits: open claims or earlier disputes of the same order have what is left. Nothing is broken. Open the order, end the open claim or the earlier dispute, then send the record again: `KAFKA_BROKERS=<brokers> go run ./packages/go/cmd/dlq-redrive -dlq-topic engagement.events.order.dlq -dry-run`, then without `-dry-run`. It sends every waiting record of that topic back to `engagement.events`; what was applied already changes nothing. The ruling then gives what is left and the row goes. Too early does no harm: the record comes back to the dead letters. They keep it for 7 days, so send it again before that. 5. Any other reason: fix the cause and send the record again in the same way. A ruling that cannot be calculated is a bug of `order` and is corrected by a release; do not change rows by SQL, and do not close the hold: the server refuses it for a dispute that was announced |
| `DisputeHoldUnconfirmed` | 1. Lag of `order.dispute`: every later dispute waits behind a record that is tried again. `audit` down stops it too, when a ruling for the buyer is first in line. 2. Parked rows of `engagement` (`OutboxRowsParked`). 3. Only when both are clean: press "Đóng khoản giữ" in the queue. The page looks for an open dispute of this return. It links one: its event was lost, so find the record in `engagement.events.order.dlq` and send it again with `dlq-redrive`; staff can rule on the dispute meanwhile, and the ruling ends the hold. It finds none: look at the disputes on the customer page of the buyer, which lists the closed ones too. One that was opened since the hold and is closed already has its ruling in the dead letters: send both records again and do not close the hold. Only without any: close with a note |

A SQL for a day without the app, read only: `SELECT dispute_id, return_id, order_id, opened_at, confirmed_at FROM order_dispute_holds WHERE closed_at IS NULL ORDER BY opened_at;`

`infra/observability/tests/test_dispute_alerts.py` uses `check` of `test_undo_alerts.py` with two series, and reads the rows and sections of the runbook.

## 6. e2e

`T/features/order/dispute_holds.feature`, tags `@order @engagement`, steps in `T/step_definitions/test_dispute_holds.py`, helpers in `T/support/dispute_holds_support.py`. Data is made through the API; the browser is used where a person reads.

| Scenario | Given and when | How each Then is read |
|---|---|---|
| A rejected return is disputed and a part is awarded | online order of 500000, return of 200000, rejected (`odr_support`). The buyer presses "Khiếu nại lên Agora" in the browser. A member with `dispute.view` and `dispute.decide` opens `/admin/undos?queue=in_dispute`, goes through the pages to the row, follows "Xem khiếu nại", investigates, types 120000, confirms | `ListOrderUndos` of both reads IN_DISPUTE before the pages are opened; badge "Đang khiếu nại", no `undo-action-dispute`, and for the seller "Tiền của đơn này được giữ đến khi có kết quả."; the confirmation does not say "toàn bộ"; after the ruling both cards say "Yêu cầu 200.000đ, Agora chấp nhận 120.000đ theo phán quyết."; `wait_count` of 130, 131, 132, then `settle` for exactly one of each and none of 106 and 107 |
| A ruling on reported cash holds the wallet until the buyer confirms | the seller has one credited online sale, which is still held; cash return of 100000 decided and reported; dispute and ruling through the API with the whole limit | `GetWalletBalance.heldForRulings` is the `money` of the undo; the wallet page has the line; 133 and 134 once; the seller's card never says that the money of the order is held, because it was paid in cash; the buyer confirms: 0 and no line |
| A lost dispute ends the cash and cannot be repeated | the same cash return; ruling for the seller | stage UNDO_DONE; 135 and 136 once; the second `CreateDispute` answers `failed_precondition` |
| An open dispute stops both account deletions | cash order, return rejected, order COMPLETED, disputed, stage IN_DISPUTE | `RequestAccountDeletion` of both: `carries_reason` OPEN_RETURNS, and none of OPEN_ORDERS, OPEN_REFUNDS, WALLET_BALANCE; staff reject the dispute, the stage is RETURN_REJECTED, the buyer's request is accepted |
| A dispute needs a return | rejected return; `CreateDispute` without `returnId` | `invalid_argument`; stage RETURN_REJECTED and DISPUTE in `allowedActions` |

- The cash sale alone would leave the wallet at 0, and `held_for_rulings` is never above the balance. So the seller needs the online sale.
- A rejected claim does not stop the automatic completion, and a rejection can be disputed for 7 days after it, so the third and fourth scenario do not race the window of 20 seconds.
- Day 7, the 24 hours and the release are proved in Postgres tests of `order` and not here.

What the present suite needs:

| File | Change |
|---|---|
| `T/support/dde_support.py` | `create_dispute` has a required `return_id` and no defendant; `resolve` sends `awardedValue` with BUYER_FAVOUR: the `awardLimit` of `GetDispute`, unless a value is given. Every caller follows (`odr_support`, `dispute_cases_ui_support`, `test_dispute_escalation`) |
| `T/step_definitions/dispute_cases_steps.py` | the new confirmation with its amount and the sentence about the whole |
| `T/step_definitions/disputes_access_steps.py`, `security/dispute_access.feature` | the order comes from `dde_support.order_with_return` with a rejected return, and the stranger names that return: HTTP 404, and the buyer still reads DISPUTE as allowed, so nothing was held. The tag `@needsOrder` goes |
| `e2e/src/api/services/engagement_service.py` | `create_dispute` and `resolve_dispute` go; nobody calls them |
| `e2e/src/pages/seller_wallet_page.py` | the line of the ruled cash |
| `e2e/tests/conftest.py` | a fixture that ends, after each scenario, the disputes that it opened and left open |

**Disputes that tests leave behind.** Today `dispute_escalation`, `cod_refund_claims` and two scenarios of `customer_care_team` leave a dispute open. From now on each would hold money for ever, fill the queue, and after 5 days fire `DisputeTooOld` on `dev`. `dde_support` remembers the ids of the disputes that it opened or that a step found; the fixture rejects those that are still OPEN or INVESTIGATING as admin, and logs a failure without failing the scenario.

Features to run on `dev`: `order/{dispute_holds,dispute_refund,cod_refund_claims,undo_feedback,cash_refund,goodwill_refund}`, `engagement/dispute_escalation`, `security/dispute_access`, `frontend/dispute_cases_ui`, `admin/{customer_care_team,undo_work}`, `identity/account_deletion_obligations`, `seller/payout_hold`.

## 7. Invariants and their tests

| Invariant | Test |
|---|---|
| The dispute button is a function of `allowed_actions` | `UndoSection.test.tsx` `follows the answer and not the list of disputes` |
| No award leaves the app outside 1 to the limit | `award.test.ts`, `DisputeCasesPanel.test.tsx` |
| A failed read of the refund never blocks a ruling, and a failed read of the disputes never hides a refund | `disputes/page.test.tsx`, `UndoSection.test.tsx` |
| A row whose dispute was not announced has no link of its own | `UndoWorkView.test.tsx` |
| No hold is closed while a dispute of its return is open or unknown | `undos/actions.test.ts` `closes no hold that has a dispute`, `UndoWorkView.test.tsx` `looks for a dispute before a hold is closed` |
| A settled refund is not ruled again | `DisputeCasesPanel.test.tsx` `offers only the end of a case that is settled` |
| The rule file, its copy and the runbook name the same alerts | `test_outbox_alert.py`, `test_dispute_alerts.py` |

## 8. Seams with M6 and M8

- M6 draws lines on the return card. The card on `/admin/disputes` is the same `UndoCard`, so it shows them without a change.
- With M6 the limit of a return of all goods holds the shipping fee, whatever the reason; that of a claim without goods never does. The form reads only `awardLimit`, so it can be above what the buyer asked for; the confirmation names the amount.
- M8 rebuilds the wallet and payout pages. Its version has to keep the line, the sentence and the text of `FUNDS_ON_HOLD`; the test names stand in `dispute-screens`.
- `/admin/wallets` needs below "Đang giữ" the line "Trong đó {số} chờ trả tiền mặt theo phán quyết." while `held_for_rulings` is above 0. Whoever of M7 and M8 merges second adds it, with the test `names the part that waits for a ruling` in `wallets/page.test.tsx` (task 3.6 of `seller-money-in-admin-app`).
- With M8 an approved payout that a ruling leaves uncovered still goes out, and the payout page of M8 warns staff with `money_short`.
- Two requirements of `dispute-cases-ui` are removed and said again under a new title, because scenarios go and a MODIFIED block may not drop one.
- The blocks of `undo-screens` and `admin-area-navigation` may be changed by M6 or M8 too. Whoever archives second copies the then present text again.

## 9. Decisions

1. **`defendantId` goes from the buyer app and from e2e here**, not in the removals: the server does not read it, and the same lines change anyway. The field of the contract goes in `disputes-removals`.
2. **Both the dialog and the action look for a dispute.** The dialog needs it to show the link, the action because a dialog can stand open.
3. **The text of `FUNDS_ON_HOLD` changes.** The contract design names only the sentence on the wallet page; the refusal repeated the old one.
4. **"Giải quyết" in the list opens the dispute.** Only the opened form has the card and the settled case. The rows of the list have the same form today, without the card, so a ruling from there would pass over both.
5. **The admin wallet page does not split the held amount until M7 and M8 are both there.** The second to merge adds the line (section 8); until then the queue "Phải trả theo phán quyết" shows the cash that is owed.
6. **The tests end their disputes.** Without it the new alert and the queue of `dev` would be about test data.
7. **A dispute that is closed already does not stop the close in the page**, as the contract design says. Its ruling still works without a hold, but the money may be released before. The runbook has the step for it.
