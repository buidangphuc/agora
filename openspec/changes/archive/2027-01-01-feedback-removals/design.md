## Context

After `order-tells-the-stage`, `notices-of-money` and `feedback-in-apps`; `payment-plain-answers` is merged. Compared with `main` at `8a8abd10d`. This change is built last.

## What goes

| Where | What | Reserved |
|---|---|---|
| `order.proto` | RPC `ListOrderReturns`, `ListOrderReturnsRequest`, `ListOrderReturnsResponse` | - |
| | `OrderReturn` 11 `auto_refund_at`, 12 `cash_part`, 13 `xu_part`, 14 `voucher_part`, 15 `valued_at`, 17 `money_state` | numbers and names |
| | `StaffReturnRow` 1 `return_request`, 2 `paid_online` | numbers and names |
| `notification.proto` | `Notification` 3 `title`, 4 `body` | numbers and names |
| | codes 5 `ORDER_CANCELLED_PAYMENT_EXPIRED_BUYER`, 6 `ORDER_CANCELLED_SELLER_UNAVAILABLE_BUYER`, 8 `ORDER_REFUNDED_BUYER`, 10 `RETURN_REFUNDED_BUYER`, 11 `RETURN_REFUNDED_XU_BUYER`, 12 `RETURN_REFUNDED_MONEY_AND_XU_BUYER`, 13 `RETURN_SETTLED_OUTSIDE_BUYER` | numbers and names |
| `payment.proto` | `PaymentRefund` 6 `reason`, `ProviderRefund` 9 `last_error_code`, `ProcessMockPaymentResponse` 3 `message` | numbers and names |
| `contracts/buf.yaml` | - | `FIELD_NO_DELETE` gets `payment.proto`, `ENUM_VALUE_NO_DELETE` gets `notification.proto` |
| `order` | `PartsOfReturn`, `ReturnParts`, `setReturnParts`, the older half of `toWireOrderReturn`, the handler and its tests | |
| `notification` | the columns in store, eraser and tests | |
| `edge/gateway` | the forwarder and its rows in the two lists | |
| `V/orders.ts` | `CashState`, `isCashState`, `BUYER_CASH_TEXT`, `SELLER_CASH_TEXT`, `STAFF_CASH_TEXT`, `getCashText`, `RETURN_KIND_TEXT`, `getReturnKindText`, `getReturnReasonText`, the parts in `ViewOrderReturn` | |
| `V/payment.ts` | `refundTransferText`, `ViewPaymentRefund.reason` | |
| `V/labels/types.ts` | `MoneyNoticeCode` and its exclusion in `labels.test.ts` | |

`getReturnStatusText` stays for the tabs of `/admin/returns`, which filter by status.
`DecideReturn` and the calls of the cash still answer an `OrderReturn` with id, status, amounts and reasons. The apps read the page again after an act and do not use more of it.

## Migration `0005_drop_sentences.up.sql` (notification)

```sql
ALTER TABLE notifications DROP COLUMN title, DROP COLUMN body;
```

Every row since `0004_notice_audience` has two empty strings there. Down: add both with an empty default. `main` is at 0003. If logistics takes 0005 before, the next free number.

## Requirements of `main` that name what goes

| Spec | Block | Delta |
|---|---|---|
| `return-refund-settlement` | "An order's returns are listed to the order's parties" | removed: `undo-stages` "The parties and staff read one list per order" |
| | "An approved return is decided by the system after the deadline", "Deciding the refund of a return writes its undo in the same transaction", "A return asks for at most what the order still allows" | the deadline is read from the list, the cash from the undo |
| `order-receipt-completion` | "can_escalate says whether the buyer can dispute a return" | removed and said again as "One rule says whether the buyer can dispute a return", without the call; a scenario changes its title, which a MODIFIED block may not do |
| `order-staff-access` | "Each order RPC asks for its own staff permission" | the three new reads instead of the call |
| `order-dispute-refund` | "A ruling for the buyer decides the refund of the return" | the state is one of the undo |
| `undo-record` | "A return is decided through DecideReturn" | the same |
| `cod-platform-share` | "Buyer and seller read the parts of a return" | the parts come from `ListOrderUndos`; the test of the buyer page and of the older notice went with the changes before, so this block is pending from the start of the step |
| `notification-user-erasure` | "An erased user leaves the chat notices of other people" | an erased sender leaves no title and no body to empty; migration 0002 stays as it ran |

`auto_refund_at` in `cod-platform-share`, and `paid_online` of `OrderCompleted` in two specs, are a column and another message. They stay. Task 1.1 searches `openspec/specs` once more, because L3 and the changes before this one move blocks.
Tests that only proved the older call go with it (`TestListOrderReturns_Handler`, `TestListOrderReturnsCanEscalatePerReturn`); the deltas name what proves the rule now, and the entries of `FEATURES.yaml` follow.

## Proof that nobody reads them

`contracts/platform/order/v1/older_feedback_contract_test.go` searches `apps`, `contexts`, `edge/gateway`, `packages`, `e2e` and `tools/seed`, as `TestTheOlderListsAreGone` does for M4, without migrations, testdata and generated code. A plain search for the proto names can never be green: `auto_refund_at` and `last_error_code` stay columns, `money_state` stays a column and a field of two events, `paid_online` a field of `OrderCompleted`. So it searches what a reader of the contract writes:

| Removed | Searched in Go | Searched in TypeScript, Python and features |
|---|---|---|
| the RPC | `ListOrderReturns` | `listOrderReturns`, `ListOrderReturns` |
| a field whose name no message of the contract has any more | `Get<Name>` | the JSON name (`cashPart`, `valuedAt`) |
| a code, a table of words | its constant | its constant |

The test takes the second row from the descriptors: a removed name that some other message still has is left out of the search, by rule and not by a list. Such a name (`money_state`, `paid_online`, `reason`, `title`, `body`, `message`) is proved by the descriptor and by the compiler, because the accessor of that message is gone. Python has no compiler, so task 1.1 reads each use of these names in `e2e` and `tools/seed` by hand; today it is `test_goodwill_refund.py:85`, which the e2e lane of `feedback-in-apps` moves to `ListOrderUndos`, and `n.get("title")` in `order_work_support.py`.
The column `provider_refunds.last_error_code` keeps the raw code of the provider for the logs of `payment` (`payment-plain-answers`).

## Docs

- `plans/money-flows/plan.md`: section 8 (`ListUndoWork` opens with one of two rights; `UndoProgressed` as built), section 9 (the table that differs, from the design of `undo-feedback-contract`), section 12 (findings 5 to 8 done, 5 and 7 were smaller than written).
- `plans/money-flows/run/wave-5.md`, as the records of the waves before.
- `docs/adr/0029`: `order` tells the stage, `notification` reads only `order.events` for undos.
