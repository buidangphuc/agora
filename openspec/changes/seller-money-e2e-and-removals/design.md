## Context

`P` = `contexts/payment/payment/internal`, `C` = `contracts/platform/payment/v1`, `G` = `edge/gateway/internal/edge`, `E` = `e2e/tests/e2e`. Read on 2027-01-01 with `main` at `0b4efec27` merged. Names, states, codes and shared texts are in the design of `seller-money-contract`, the texts of the admin pages in sections 5 to 8 of `seller-money-in-admin-app`. This change has no table, state, event, notice, transaction, query or refusal of its own.

It reaches `main` in two parts:

| Part | Sections of `tasks.md` | Goes with |
|---|---|---|
| First | 2 (page objects, steps, features, entries in `FEATURES.yaml`) and 4 (docs) | the one PR of changes 1 to 8 |
| Last | 3 (removals) | a PR of its own, after the first is on `dev` and its scenarios are green |

A merge releases to `dev` by itself and then runs the scenarios that the released services name (`auto` in `tools/devenv/pipeline.py`). `FEATURES.yaml` of `payment` and `apps/admin` name `admin/payout_queue` and `admin/finance_team`, so with the e2e part in a later PR they would press buttons that are gone. The e2e part needs nothing from the removals: it already reads `can_approve` and the statement.

What the code does today:

- `E/step_definitions/payout_queue_steps.py` completes a PENDING payout with one click, sends COMPLETED without an approval and expects one audit event for each payout. All three become false with `payout-states`.
- The same file reads `canComplete` of a row (line 109). It becomes `canApprove` in the first part.
- `AdminPayoutsPage.open()` has no state in its address, so it finds only PENDING rows.
- `E/step_definitions/staff_groups_steps.py:124` sends `PAYOUT_OUTCOME_PAID`, which the contract never had.
- `contracts/buf.yaml` already allows `payment.proto` to delete an RPC, a message and a field when number and name are reserved.
- No file of `tools/seed` names a payout or a settlement.

## e2e

### Scenarios

| Feature | Scenario | Change | Waits for the return window |
|---|---|---|---|
| `admin/payout_queue` | An admin completes one payout and rejects the other | approve, then pay; reject by choice; a transfer that is recorded too late; keeps its title | yes, as today |
| | The bank returns a payout that was paid | new | yes |
| | The money of a banned seller | the release is at the approval; keeps its title | yes, as today |
| `admin/finance_team` | Rejects a payout | reason by choice; the refused call sends APPROVED | yes, as today |
| `admin/staff_groups` | Voucher team: Everything else is refused | the refused call sends APPROVED | no |
| `admin/wallet_corrections` | A correction opens a debt and a write-off closes it | new file | no: the sale may still be held |
| `seller/order_statement` | A cash order says what the seller has in hand | new file | no |
| `payment/psc_commission` | A 40% partial refund returns 40% of the commission | `GetOrderStatement` | no |

The scenarios that wait keep `@destructive`.

```gherkin
  @destructive
  Scenario: Payout queue: An admin completes one payout and rejects the other
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    When the seller requests payouts of 100000 and 150000 on the wallet page
    Then the payout queue lists both payouts oldest first
    When an admin approves the payout of 100000 on the payout page
    Then the payout of 100000 waits for its transfer
    When an admin records the transfer of the payout of 100000 on the payout page
    And an admin rejects the payout of 150000 on the payout page for wrong bank details
    Then the seller has exactly 1 PAYOUT entry of -100000 with status COMPLETED
    And the seller has exactly 1 PAYOUT entry of -150000 with status REJECTED
    And the seller has exactly 1 PAYOUT entry of 150000 with status REJECTED
    And the seller's balance is 375000
    And the seller has no pending payout
    And audit holds the approval and the transfer of the first payout and the rejection of the second
    And the wallet page of the seller shows the transfer code of the first and the reason of the second
    When an admin records the same transfer of the payout of 100000 again
    Then the call succeeds
    And the answer says that the payout was already resolved
    And the seller's balance is 375000
    Given the seller has requested a payout of 120000
    And the payout of 120000 is approved
    When an admin opens the transfer of the payout of 120000 on the payout page
    And a colleague records that the payout of 120000 was not sent
    And the admin confirms the transfer
    Then the dialog stays open with the transfer code and says that the money is back
    And the seller has exactly 1 PAYOUT entry of -120000 with status FAILED
    And the seller has exactly 1 PAYOUT entry of 120000 with status FAILED
    And the seller's balance is 375000

  @destructive
  Scenario: Payout queue: The bank returns a payout that was paid
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    And the seller has requested a payout of 100000
    And the payout is approved and paid
    When an admin records on the payout page that the bank returned the payout
    And the same return is recorded again
    Then the answer says that the payout was already resolved
    And the seller has exactly 1 PAYOUT entry of -100000 with status FAILED
    And the seller has exactly 1 PAYOUT entry of 100000 with status FAILED
    And the seller's balance is 475000
    And the seller is told once each of the approval, the transfer and the return

  @destructive
  Scenario: Payout queue: The money of a banned seller
    Given ... as today
    When the admin bans the seller through SetUserStatus
    And an admin approves the payout of the banned seller on the payout page with the release
    And an admin records the transfer of the payout of the banned seller on the payout page
    Then the payout of the banned seller is completed
    And audit holds the release at the approval and not at the transfer
```

```gherkin
@admin @fintech
Feature: Staff correct a wallet and end a debt
  (change seller-money-e2e-and-removals)

  Scenario: Wallet corrections: A correction opens a debt and a write-off closes it
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And a wallet team member with wallet.view and wallet.adjust created through the gateway
    Then a member with wallet.view alone gets HTTP 403 for a correction of the sale
    And the seller's balance is 475000
    When the member takes 495000 out of the wallet by correcting the sale
    Then the seller reads a debt of 20000 from a correction of that order
    When the member writes off the debt of 20000 on the page of debts
    Then the seller's balance is 0
    And the seller reads no debt
    And the seller is told once of the debt and once of its end, and not of a correction
    And audit names the member for both
```

```gherkin
@seller @fintech
Feature: The statement of an order
  (change seller-money-e2e-and-removals)

  Scenario: Order statement: A cash order says what the seller has in hand
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has received a cash order of "L"
    When the seller opens the order in the seller app
    Then the page says that 500000 in cash was received outside the wallet
    And a payment team member with payment.view reads the same by the id of the order
    And the statement has no entry and a net of 0
    And "b1" gets HTTP 404 for the statement
```

In `psc_commission` the last steps become:

```gherkin
    When the seller reads the statement of the order
    Then the statement totals COMMISSION -14000, COMMISSION_REVERSAL 5600 and REFUND_DEDUCTION -112000 at 500 bps
    And the net of the statement equals the seller's balance growth
```

An order that pays 500000 leaves 475000 in the wallet: the commission is 25000. 495000 out of it gives the debt of 20000.

### How each step proves its fact

| Step | Reads |
|---|---|
| waits for its transfer | `ListPayouts` with PROCESSING has the payout, its full number, its transfer code and no `paidAt`; the ledger line still reads PENDING; the seller has no `PAYOUT_PAID_SELLER` |
| records a transfer | the page with `?status=processing`; the dialog shows the transfer code of the API and has no field; one confirmation. The code is kept for the later steps |
| a transfer recorded too late | the dialog is open before the colleague calls `ResolvePayout` with FAILED and NOT_SENT through the API. After the confirmation the dialog is still there with the transfer code, and it shows the text of `PAYOUT_MONEY_IS_BACK` |
| audit of a payout | `payment.resolve_payout` events of the payout by `outcome`: exactly one for each act. Neither the account number nor the transfer code is in them |
| told once | `matching` by code after `settle`, for a seller that only this scenario has: `PAYOUT_APPROVED_SELLER`, `PAYOUT_PAID_SELLER`, `PAYOUT_FAILED_SELLER`; for the debt `DEBT_OPENED_SELLER`, `DEBT_CLOSED_SELLER`, and none of `WALLET_CREDITED_SELLER` and `WALLET_DEBITED_SELLER` |
| reads a debt | `GetWalletBalance` of the seller: balance -20000, `debt.cause` CORRECTION, `debt.orderId`; the wallet page shows "Đang nợ" |
| audit of a correction | two `payment.wallet_adjust` events with the seller as target and the member as actor, with reason and amount |
| cash | `GetOrderStatement` until `cash.received` is 500000, because `payment` hears of the completed order from an event |
| no open payout | the row of the debt does not show "Có yêu cầu rút tiền chưa xong". A write-off is refused while a payout is open, so a failure here names the cause |
| totals | the set of totals is exactly `ORDER_SETTLEMENT` with the credit of the order and the three named ones |

### Page objects

| File | What |
|---|---|
| `e2e/src/pages/admin_payouts_page.py` | `open(status)`; `APPROVE` "Duyệt", `CONFIRM_APPROVE` "Xác nhận duyệt", `PAID` "Đã chuyển tiền", `TRANSFER_CODE` "Mã chuyển khoản", `CONFIRM_PAID` "Xác nhận đã chuyển tiền", `RETURNED` "Ngân hàng trả lại tiền", `CONFIRM_RETURNED` "Xác nhận tiền đã trở lại", the toasts of the design of the page; the reason is a radio. `COMPLETE`, `CONFIRM_COMPLETE`, `REASON_FIELD` and `COMPLETED_TOAST` go |
| new `admin_wallets_page.py` | opens one wallet; "Sửa dòng này" in the line of the sale; the form opens with "Trừ khỏi ví" and 475000, the whole batch; the step changes the amount to 495000; "Tiếp tục"; "Xác nhận điều chỉnh"; the toast "Đã ghi điều chỉnh.", because no open item belongs to the sale of the scenario. The page is opened after the credit is seen, because the form sends the balance that the page showed. A correction that settles an item ends in a dialog with "Đóng" and without a toast |
| new `admin_debts_page.py` | `find_row` by the seller through "Trang sau"; "Xóa nợ"; the form shows the balance -20000, and the amount is filled in with the debt of 20000 and is not changed; "Tiếp tục"; "Xác nhận xóa nợ"; `OPEN_PAYOUTS` "Có yêu cầu rút tiền chưa xong" with its links "Chờ duyệt" and "Cần chuyển tiền" |
| `admin_payments_page.py`, `seller_order_detail_page.py` | the cash sentence of the statement |

The row of a payout is found by its account name, which is random. Its buttons are looked up inside the row and those of a dialog inside the dialog, because "Đã chuyển tiền" is also the name of a filter. `find_row` of both lists follows the cursor, because `dev` holds rows of other runs.
Steps of corrections and of the statement stand in new files, `wallet_corrections_steps.py` and `order_statement_steps.py`, so that M6 and M7 meet them nowhere.

## What goes, in the last PR

| Where | What | Reserved |
|---|---|---|
| `payment.proto` | RPC `GetOrderSettlement`, `GetOrderSettlementRequest`, `GetOrderSettlementResponse` | – |
| | `PayoutRequest` 9 `resolution_reason`, `ResolvePayoutRequest` 3 `reason`, `PayoutQueueRow` 3 `can_complete` | numbers and names |
| | the comments that still name them: on `can_complete` and, if it is left, the sentence about it on `seller_banned` | |
| `contracts` tests | `C/monetization_compat_test.go`: the two tests `SettlementSemanticsDocumented` and `SettlementNotFoundDocumented`, `GetOrderSettlementShape`, and the older messages in `NoFloatMoney`, which stays for the fees; the rows of `C/{undo_money,xu,xu_refund}_contract_test.go`; three fields in `C/payout_queue_contract_test.go`; the name in `contracts/platform/identity/v1/trust_legal_compat_test.go` (24 RPCs are left); two entries in `contracts/fixed_sets_contract_test.go` | |
| `P` | `store/order_settlement.go` and its test, `rpc/order_settlement.go`, the method in `store/settlement.go` and `store/fake/settlement.go`, `Service.GetOrderSettlement`, its two cases in `rpc/finance_rights_test.go` | |
| | the line that fills `CanComplete` in `rpc/payout_queue.go`; what still reads `GetCanComplete` or `GetResolutionReason` in `rpc/payout_queue_test.go` and `rpc/banned_seller_test.go`. `TestListPayoutsReturnsBalanceAndCanApprove` stays and reads `can_approve` only | |
| `G` | the forwarder in `payment.go`, its two tests in `payment_settlement_test.go`, the line in `write_once_test.go`. `TestChargeSellerFeeIsNotRoutedAtTheGateway` stays in that file: two main requirements name it | |
| `apps/admin` | `PAYOUT_NOT_PENDING` in `lib/gateway/payouts.ts` and its test | |
| Docs of the units | the row of `GetOrderSettlement` in the README of `payment` and `gateway`; their entries in `FEATURES.yaml` of `payment`, `gateway`, `contracts` | |

`ErrNotSettled` stays: the credit of a sale uses it. `payout-states` has already dropped the column `resolution_reason`, the code that fills `PayoutRequest.resolution_reason` and reads `ResolvePayoutRequest.reason`, and the row `PAYOUT_NOT_PENDING` of `refusal-reasons.json`. It still fills `can_complete`, with the value of `can_approve`, until this change. `seller-money-in-seller-app` and `seller-money-in-admin-app` have already moved to the statement and to `can_approve`.

**The figures keep their tests.** `rpc/get_order_settlement_test.go` becomes `rpc/order_statement_figures_test.go` with the same sales and undos. Its fixture stays, because `rpc/wallet_ledger_test.go` uses it.

| Older field | In the statement |
|---|---|
| `credited` | total `ORDER_SETTLEMENT` |
| `commission` | total `COMMISSION`, negative |
| `commission_reversed` | total `COMMISSION_REVERSAL` |
| `refund_deducted` | total `REFUND_DEDUCTION`, negative |
| `platform_voucher_clawback`, `xu_clawback` | totals `PLATFORM_VOUCHER_CLAWBACK`, `XU_CLAWBACK`, negative |
| `compensation` | total `COMPENSATION` |
| `net`, `commission_rate_bps`, `xu_credited` | the same names |

The tests of access, of an unknown order and of an empty id go; `rpc/order_statement_test.go` of `order-statement-and-loose-money` has them for the new call. It has none for "a read writes nothing", so that test moves with the figures: `TestReadingAStatementWritesNothing` reads the statement ten times and compares balance and number of entries. `P/store/storetest/refund.go` reads seller and platform voucher from the older view in two places. It takes them from `OrderStatement(ctx, orderID, store.StatementReader{Staff: true})`: the seller as it is, the voucher as the total `ORDER_SETTLEMENT` minus the value of the payment.

## Proof that nobody reads them

`C/older_seller_money_contract_test.go` checks the descriptor, and then searches `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` as `TestTheOlderFeedbackIsGone` of `order` does: `.go`, `.ts`, `.tsx`, `.py` and `.feature`, without migrations, test data and generated code.

| Removed | Searched in Go | Searched elsewhere |
|---|---|---|
| the RPC and its messages | `GetOrderSettlement\w*` | `[gG]etOrderSettlement\w*` |
| `can_complete`, `resolution_reason` | `GetCanComplete`, `GetResolutionReason` | `canComplete`, `resolutionReason` |
| `reason` | not searched: other messages have a field of this name. The compiler finds its accessor in Go and TypeScript; the two callers in `E` are read by hand | |
| the refusal | `PAYOUT_NOT_PENDING` | `PAYOUT_NOT_PENDING` |

The word boundary keeps `OrderSettlementCard` and the wallet type `ORDER_SETTLEMENT` out of it.

## Docs

`plans/money-flows/plan.md`. M6 and M7 write in it too, so M8 adds blocks of its own and changes only its own rows:

| Section | Change |
|---|---|
| 5, after "As built (M4)" | "As built (M8)": the columns of `payout_requests`, `wallet_adjustments`, `wallet_adjustment_items`, `reconciliation_amounts`, `seller_debts`, `erased_accounts`; `provider_refunds.version`; the account `adjustment` |
| 6.3 | the two ways to FAILED with their codes; a rejection only from PENDING; where the money of an erased owner stands |
| 8 | the rows of the three events (key of `UnmatchedMoneyChanged` is the id of the money), `ResolvePayout` (staff only, never the own payout), `CreateAdjustment`, `ListReconciliationItems`, `GetOrderStatement` (a seller who has something of the order in the books, and `payment.view`), a row for `ListSellerDebts` |
| 9, after "As built in M5" | "As built in M8", below |
| 12 | finding 2 done; the sentence on what is still open loses findings 11 and 12 and the notices of payouts |
| 11 | "a completed payout has a bank reference" becomes "has a transfer code"; "As built (M8)": the nightly check of the kept shipping fee is in `order_zero` of `payment`, for a cash order with its xu and voucher part only. `BACKLOG.md` gets no point about it |
| 13 | "Settled by the owner on 2027-01-01 for M8" stands there already and stays as it is |

| Plan | Here | Why |
|---|---|---|
| `sent_at` of a payout | `approved_at` and `paid_at` | two facts |
| `state` of a correction | none | no second person yet (D6) |
| a correction names an item of the comparison | or a batch; it settles that item, or the one that its batch explains, and those that staff name beside it | the ledger is append-only, so a wrong batch is found every night; the other items of the order stay visible |
| the bank reference of a payout | a transfer code that the system makes at the approval | nobody types a reference (owner). A second transfer for one payout is no longer noticed by the system |
| the bank reference of a correction | none; a correction carries the balance that the page showed, and another one is refused | nobody types a reference (owner). After the balance was read again the same transfer can be booked twice, and the list of corrections is the only sign |
| a correction has a note | none; item, batch, reason and amount are filled in | the owner wants no typing, and a typed text could hold an account number |
| a repayment ends a debt | it may be more than the debt or come without one | the rest goes into the wallet (owner) |
| parties read the statement | the seller and staff, not the buyer | it shows commission and what the seller earns |
| a statement of an order | of one seller of the order | a sale that was booked for the wrong seller leaves batches of two |
| staff type a reason for a rejection | one of five codes | a notice holds no typed text |
| all money that fits no order is told | not when nobody knows the payer, and not what a cancel already tells | nobody to tell, or told twice |

`plans/money-flows/run/wave-8.md`: packages, results, defects that got past a check, lessons, open points, in the form of `wave-5.md`. It is written from what happened, not before. The last PR adds the result of the run on `dev` and the removals, and takes `GetOrderSettlement` out of `plan.md`.

`docs/adr/0029`, one paragraph after the two "As built" ones and one change:

- "As built (seller's money): `payment` tells payouts, debts, corrections, released orders and money that fits no order with three events of its own on `payment.events`, and `notification` reads them in the group `notification.payment`. `order` ignores them. None of them is an undo, and none is stored in `order`."
- "Kept whole": "payout state and its entries" becomes "payout state, its entries, the debt of the seller and its event; a correction, its entries and the debt".

`docs/legal/cau-hoi-dpo-phap-che.md`:

| Place | Text |
|---|---|
| PL-4, row "Yêu cầu rút tiền" | Số tiền, trạng thái, ngân hàng nào, mã chuyển khoản do hệ thống tạo, lý do từ chối hoặc không thành công (chọn từ danh sách có sẵn). Số tài khoản và tên chủ tài khoản ngân hàng đã bị xóa. |
| PL-4, new row "Điều chỉnh ví, khoản nợ của người bán" | Số tiền, lý do, thời gian, mã tài khoản, mã đơn hàng. Không có mã giao dịch ngân hàng và không có ghi chú của nhân viên. |
| PL-4, new row "Danh sách tài khoản đã xóa của phần thanh toán" | Mã tài khoản và thời điểm xóa, để không báo tin cho người đã xóa tài khoản và không cộng tiền vào ví của họ |
| PL-4, question 4 | Ngân hàng có thể trả lại một khoản rút tiền sau khi người bán đã xóa tài khoản. Hiện số tiền đó nằm ở Agora, trong danh sách "Tiền trả về không có chủ", và không chi được. Agora phải giữ bao lâu, có phải tìm người nhận không, và sau đó được xử lý thế nào? |
| PL-4, "Trong lúc chờ" | adds: tiền trả về không có chủ vẫn để riêng, không chi và không tính là doanh thu |
| Purposes, row "Tài khoản ngân hàng, sổ ví" | Tài khoản ngân hàng (nhân viên có quyền xem rút tiền đọc được đủ số cho đến khi khoản rút kết thúc), sổ ví |
| Periods | new row "Danh sách tài khoản đã xóa của phần thanh toán": **Chưa có thời hạn** |

The check table gets a row for each statement, with the code and the test of `payout-states` and `wallet-corrections` as they stand in the branch of the first PR. The id of PL-4 and the numbers of its questions 1 to 3 stay.

## Files shared with M6 and M7

| File | At the merge |
|---|---|
| `plan.md` | keep the blocks of all three; the sentence on what is open is written again by whoever merges last |
| `C/payout_queue_contract_test.go`, `trust_legal_compat_test.go` | M7 adds no RPC of `payment`; M8 counts again |
| `e2e/src/pages/seller_order_detail_page.py` | M6 changes the return card, M8 adds one property |

## Decisions

- **The docs go with the first PR.** They describe what that PR releases. Only what is about the removals waits.
- **The proof that a read writes nothing stays.** It moves to the statement and is not given up, because no requirement of `order-statement-and-loose-money` holds it.
- **The return by the bank is a scenario of its own.** At the end of the first one it would test a wallet that has three other payout lines. It costs one more wait for the return window, 20 seconds on `dev`.
- **The transfer that is recorded too late stands at the end of the first scenario.** It needs money that can be withdrawn, and a scenario of its own would wait for the return window once more.
- **The approval and the transfer before that return go through the API.** The first scenario proves the two pages.
- **The correction has no wait.** A correction about an order is allowed while its money is held.
- **The write-off is made on the page of debts** and the correction on the page of the wallet, so that one scenario opens both new pages.
- **The transfer code is read from the page and from the API and never typed.** The dialog has no field, so a scenario that fills one fails.
- **No scenario starts from an open item.** An item needs a wrong booking and two runs 15 minutes apart. The tests of `wallet-corrections` cover it against the database, and those of the admin app the form.
- **The repayment has no scenario.** It differs from the write-off by an account and its limit, which the tests of `wallet-corrections` cover.
- **A changed balance has no scenario.** It needs a second booking between the opening of a form and its confirmation. The tests of `wallet-corrections` and of the admin app cover it. The scenario of the correction shows that the balance of both pages is the one that `payment` expects.
- **The figures are tested again at the new call before the older one goes**, so that no number is lost between two calls.

## Risks

| Risk | Answer |
|---|---|
| The pages end with other texts than the design of the admin app | task 1.1 reads the merged pages first |
| Main requirements of other parts still name a test that goes | `ui-seller` names `get_order_settlement_test.go` in four scenarios, and the delta of `seller-money-in-seller-app` no longer does. Task 1.1 looks once more; `spec_proofs.py` turns red otherwise |
| `dev` has rows of other runs | every list is read to its end, and each row is found by an id or a random name |

## Owner questions

None is open. Q1, Q2, Q4 and Q5, settled in `seller-money-contract`, decide words that the scenarios and the docs repeat: Q1 the choice of a reason, Q2 question 4 of PL-4, Q4 the HTTP 404 of the buyer, Q5 the row of `ResolvePayout` in the plan.
