## Context

- `contexts/analytics/analytics/internal/events/order.go:38-49` reads `OrderPaidEvent`, `OrderCancelled`, `ReturnRefunded` and `OrderRefundRecorded`. A fact has the id `<envelope id>-<line>` (`:188`), so the old and the new event of one decision never meet as duplicates.
- `contexts/messaging/notification/internal/events/order.go:42-67` maps eleven types; `buildOrderNotification` (`:92`) gives at most one notice.
- `contexts/growth/referral/internal/consumer/consumer.go:130` reads `OrderCompleted` and `ReturnRequested`; `internal/store/attribution_pg.go:300` releases by `release_at` alone.

The three units share no file, so three people can build them at once. Each edits only the block of its unit in `contracts/event_types_contract_test.go`.
`TestEveryEventTypeInCodeNamesAContractMessageWithAProducer` asks for a producer of `ReturnChanged` and `UndoProgressed` and for none of `OrderRefundRecorded`: it is green only once this change and `goodwill-refund` are both merged into the branch of the step.

## analytics

One function `undoFacts(env)` in the place of `cancelledFacts`, `returnFacts`, `directRefundFacts` and `refundFacts`.

1. `sale_paid_at` unset: no row and no failure. This comes first, because a cash order and an unpaid cancel are normal.
2. No `order_items`: `ErrCorrectionWithoutLines`, as today. `goods_undone` below `goods_value`, a negative amount or `goods_undone > goods_paid`: a decode failure.
3. `after = goods_undone`, `before = goods_undone - goods_value`, `share(x) = floor(line value * x / goods_paid)`.
4. The rows:

| Case | `line_amount` | `quantity` |
|---|---|---|
| `goods_paid > 0` | `share(before) - share(after)` | the negative quantity when `before < goods_paid` and `after = goods_paid`, else 0 |
| `goods_paid = 0`, the undo closes the goods | the negative line value | the negative quantity |
| `goods_paid = 0`, it does not | no row | no row |

The undo closes the goods of an order whose goods were paid by vouchers when `all_goods_undone` is true and `order_value = 0 or before_value < order_value`. `all_goods_undone` is false for every goodwill refund of such an order, also for one of the whole shipping fee: the buyer keeps the goods and the sale stays. The flag alone would reverse the lines a second time with a later cancel, which always
sets it.

A line whose amount and quantity are both 0 gets no row: an undo of shipping corrects no sale. `status` is `CANCELLED` for CANCEL and `REFUNDED` for RETURN and GOODWILL, because `forecast` filters by these words.
`occurred_at` is `sale_paid_at`, `recorded_at` the time of the envelope. The view `order_facts_net` does not change.

Numbers that move: a claim that was cut lowers the revenue by what was given and no longer by what was asked. An order that cost less than its shipping fee has `goods_paid = 0`; a partial undo of it lowers nothing until the goods close.

Worked, two lines of 400000 and 100000, goods paid 500000: goodwill of 200000 gives -160000 and -40000 with no unit; a return of 300000 then gives -240000 and -60000 with both quantities; a goodwill of 35000 shipping before them gives no row. A cancel after the
goodwill of 200000 gives the same rows as the return, with the status CANCELLED.

## notification

`buildOrderNotification` returns `[]*notificationv1.Notification`; all of one event are written in the one transaction with its duplicate mark. The types `OrderCancelled`, `ReturnRequested`, `ReturnRefunded`, `ReturnSettledOutside` and `OrderRefundRecorded` leave
the handler.

| Event | To | Title | Body | Link |
|---|---|---|---|---|
| `UndoDecided` RETURN, PROVIDER | buyer | Yêu cầu trả hàng đã được chấp nhận hoàn | Đơn {mã} được chấp nhận hoàn {tiền và xu}. | order |
| `UndoDecided` GOODWILL, PROVIDER, money above 0 | buyer | Đơn hàng được chấp nhận hoàn tiền | Đơn {mã} được chấp nhận hoàn {tiền và xu}. | order |
| `UndoDecided` GOODWILL, SELLER_CASH, money above 0 | buyer | Người bán cần trả bạn tiền mặt | Người bán cần trả bạn {tiền} tiền mặt cho đơn {mã}. {xu text} Nếu chưa nhận được, hãy khiếu nại sau 3 ngày. | order, `?tab=returns` |
| the same with actor STAFF | also the seller | Bạn cần trả tiền mặt cho người mua | Agora đã chấp nhận hoàn {tiền} cho đơn {mã}. Trả tiền mặt cho người mua, rồi bấm "Đã trả". | `/seller/orders/{mã}?tab=returns` |
| `UndoDecided` GOODWILL, either channel, money 0 | buyer | Đơn hàng được chấp nhận hoàn xu | Đơn {mã} được chấp nhận hoàn {xu} xu. | order |
| `UndoDecided` CANCEL, `PAYMENT_EXPIRED` | buyer | as today | as today | as today |
| `UndoDecided` CANCEL, `SELLER_UNAVAILABLE` | buyer | as today | as today; with `sale_paid_at` and a value above 0 the parts that are left: `money` and `xu` of the undo | as today |
| `UndoDecided` RETURN, SELLER_CASH; every other CANCEL | nobody | | the first is told with the report, as today | |
| `ReturnChanged` PENDING | seller | Yêu cầu trả hàng mới | as today | as today |
| `ReturnChanged`, every other status | nobody | | M5 | |
| `UndoProgressed` SELLER_SAYS_PAID | buyer | Người bán báo đã hoàn tiền | as today, with `xu` | as today |
| `UndoProgressed`, every other state | nobody | | M5 | |

- `{tiền và xu}` is `partsText`. The buyer of a cut claim now reads what he gets: 229000 and not 300000 in the example of `undo-record`.
- The handler has to look at the channel, not only at the kind: a cash return would otherwise read "đã được chấp nhận hoàn tiền" as if Agora sent it.
- The seller is told about a cash refund by staff in M3 and does not wait for M5, because he owes money from that moment and nothing else says so. His own refund does not notify him.
- An event without the id of its reader is skipped with a warning, as today.

## referral

Migration `contexts/growth/migrations/referral/0002_returns_closed.up.sql`:

```sql
ALTER TABLE referral_rewards ADD COLUMN returns_closed_at TIMESTAMPTZ;
DROP INDEX idx_referral_rewards_status_release;
CREATE INDEX idx_referral_rewards_status_closed ON referral_rewards (status, returns_closed_at, id);

CREATE TABLE referral_closed_orders (
    order_id         VARCHAR(64) PRIMARY KEY,
    closed_at        TIMESTAMPTZ NOT NULL,
    all_goods_undone BOOLEAN     NOT NULL
);
CREATE INDEX idx_referral_closed_orders_at ON referral_closed_orders (closed_at);
```

Down drops the new column, table and indexes and creates the old index again. Only the sweep read the old index.

`ApplyReturnsClosed(ctx, ReturnsClosedInput{EventID, OrderID, ClosedAt, AllGoodsUndone, At})` replaces `ApplyReturnRequested`. In one transaction: the processed mark; `pg_advisory_xact_lock(hashtextextended('referral_order:' || order_id, 0))`; the row in
`referral_closed_orders`, `ON CONFLICT DO NOTHING`; the reward of the order, if any, with the lock of the referrer's code first, as today. Then:

- `all_goods_undone`: PENDING or HELD becomes VOID, and the referral goes from QUALIFIED to ATTRIBUTED, the statement of today.
- else: `returns_closed_at = closed_at` on a PENDING or HELD reward.

`ApplyOrderCompleted` takes the same advisory lock before it reads the closed order, and then:

- closed with all goods undone: no reward, the referral stays ATTRIBUTED;
- closed otherwise: the reward is written with `returns_closed_at`;
- not closed: as today.

The two events of an order have one key and normally come in order. The table is for an `OrderCompleted` that was parked and sent again after the closing: without it the reward would wait for ever. Rows older than the retention of
`referral_processed_events` go with the same purge.

`ReleaseDue` selects `status = $1 AND (returns_closed_at IS NOT NULL OR NOT EXISTS (<code of the referrer>))`, ordered by `returns_closed_at, id`, with `RewardPending` as parameter: `sqlguard` of `origin/main` refuses a typed status in the SQL of this unit.
A partial index on the status could not serve a parameter in a generic plan, so the index has the status as its first column. `release_at` is no longer read by the sweep; it stays the date on the page. A reward that staff released from
review becomes PENDING again and waits for the same mark. The signals, the caps and the outbox do not change.

What changes for people: the reward of an order whose return was only asked for, rejected or partial is now paid. A reward waits longer than the window while a return, a rejection of less than 7 days or owed cash is open. While it waits, a further order of the
invitee earns nothing, as today; that wait grows from the return request to the closing, and after a void only an order completed later qualifies.

## Races

| Race | What decides |
|---|---|
| Release against a void | the row of the reward: both are conditional on its status, and the release needs the mark that only the other branch of the same event sets |
| `OrderReturnsClosed` against an `OrderCompleted` that comes again | the advisory lock of the order; the second one sees the row of the first |
| Two sweeps | the code row and the status, as today |
| The same event twice | `referral_processed_events`; for `analytics` the id of the fact; for `notification` the consumer mark |
| A goodwill refund after the closing | the reward is decided; nothing is taken back |

## e2e

- `features/referral/referral_reward.feature`: the scenario keeps its name. "bob" returns the whole cash order, the shop refunds it, reports the cash and "bob" confirms it; the reward is void after the window of 20 seconds and a sweep. The steps wait 60 seconds in
  the place of `CONSUME_WAIT_S = 15`. The next order is completed after that.
- `features/order/direct_refund.feature`: the title "Đơn hàng được chấp nhận hoàn tiền" (`test_direct_refund.py:17`). `goodwill-refund` owns the file and takes the title from this table.
- `features/analytics/net_order_facts.feature`, `order/banned_seller_orders.feature` and `notification/order_work.feature` run unchanged.
