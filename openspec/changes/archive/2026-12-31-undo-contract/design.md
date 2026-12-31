## Context

Plan section 8 names the content of `UndoDecided`. Taken by C1 already: `OrderReturn.reason_code = 16` (`order.proto:554`) and `CreateReturnRequestRequest.reason_code = 4`
(`order.proto:563`). The logistics session adds fields to `OrderShipped`, `Order.delivered_at` and values to `CancelReason`; nothing here touches these three.

## Enums (new, after `ReturnStatus`, `order.proto:509`)

```proto
enum ReturnStatus {            // existing: add the last line
  RETURN_STATUS_REFUND_DECIDED = 6; // The refund is decided and its amounts are final. Whether the money arrived is on the undo.
}

enum ReturnDecision {
  RETURN_DECISION_UNSPECIFIED = 0;
  RETURN_DECISION_APPROVE = 1;
  RETURN_DECISION_REJECT = 2;
  RETURN_DECISION_REFUND_NOW = 3;
}

enum UndoKind {
  UNDO_KIND_UNSPECIFIED = 0;
  UNDO_KIND_CANCEL = 1;
  UNDO_KIND_RETURN = 2;
}

enum UndoActor {
  UNDO_ACTOR_UNSPECIFIED = 0;
  UNDO_ACTOR_BUYER = 1;
  UNDO_ACTOR_SELLER = 2;
  UNDO_ACTOR_STAFF = 3;
  UNDO_ACTOR_SYSTEM = 4;
  UNDO_ACTOR_DISPUTE = 5;
  UNDO_ACTOR_ENFORCEMENT = 6;
}

enum UndoChannel {
  UNDO_CHANNEL_UNSPECIFIED = 0;
  UNDO_CHANNEL_PROVIDER = 1;    // payment sends the money back
  UNDO_CHANNEL_SELLER_CASH = 2; // the seller gives the buyer cash
  UNDO_CHANNEL_NONE = 3;        // the money was never collected
}

enum UndoMoneyState {
  UNDO_MONEY_STATE_UNSPECIFIED = 0;
  UNDO_MONEY_STATE_NOTHING_TO_SEND = 1;
  UNDO_MONEY_STATE_TO_SEND = 2;
  UNDO_MONEY_STATE_NOT_COLLECTED = 3;
  UNDO_MONEY_STATE_SELLER_OWES = 4;
  UNDO_MONEY_STATE_SELLER_SAYS_PAID = 5;
  UNDO_MONEY_STATE_SELLER_OWES_RULED = 6;
  UNDO_MONEY_STATE_CASH_DONE = 7;
  UNDO_MONEY_STATE_CASH_CLOSED = 8;
}
```

Values that no code of M2 writes are left out: `GOODWILL` comes with M3, `DELIVERY` with logistics wave 1, `ON_THE_WAY`, `STUCK`, `PAID` and `PAID_BY_HAND` with M4. Each is additive.

## `UndoDecided` (new, after `OrderCancelled`, `order.proto:998`)

```proto
// One decision that takes back a sale, whole or in part. Its amounts never change. Topic order.events, key order id,
// event id "undo-decided:<undo_id>". value = money + xu = goods_value + shipping_value. Integer VND, 1 xu = 1 VND.
message UndoDecided {
  string undo_id = 1; // cancel:<order_id> or return:<return_id>: the refund key of payment
  string order_id = 2;
  string buyer_id = 3;
  string seller_id = 4;
  int32 seq = 5; // 1, 2, 3 per order
  UndoKind kind = 6;
  string return_id = 7; // set for RETURN
  UndoActor actor = 8;
  UndoChannel channel = 9;
  CancelReason cancel_reason = 10; // set for CANCEL
  ReturnReason return_reason = 11; // set for RETURN; UNSPECIFIED when the buyer sent none
  int64 before_value = 12;         // value undone before this undo
  int64 value = 13;
  int64 goods_value = 14;
  int64 shipping_value = 15;
  int64 money = 16;
  int64 xu = 17;
  int64 platform_voucher = 18; // the part of the platform voucher that the seller gives back; not part of value
  string currency = 19;
  google.protobuf.Timestamp decided_at = 20;
  int64 order_value = 21;             // money + xu of the whole order
  int64 goods_paid = 22;              // the part of order_value that paid goods
  int64 goods_undone = 23;            // sums over the order, this undo and earlier direct refunds included
  int64 shipping_undone = 24;
  int64 platform_voucher_undone = 25;
  bool all_goods_undone = 26;
  google.protobuf.Timestamp sale_paid_at = 27; // unset when the order was never paid online
  int64 asked_value = 28;                      // what the claim asked for; 0 for CANCEL. value is lower after a direct refund
  repeated OrderLineItemFact order_items = 29; // the lines of the whole order, as in OrderPaidEvent
}
```

- `goods_undone`, `platform_voucher_undone` and `all_goods_undone` are sums and not only parts, because `payment` books the difference between the sum and its own entries. So a direct
  refund that `payment` split by the old rule is corrected by the next undo (`undo-booking`, design).
- `asked_value` equals `ReturnRefunded.refund_amount`, so both events with one key pass `ReplayOf` (`refund.go:112`), and `payment_refunds.requested_amount > 0` holds for an undo of value 0.
- `order_items` has no reader in M2. M3 moves `analytics` to this event and then changes readers only.

## RPCs and requests (`OrderService`, after `ListOrderReturns`, `order.proto:253`)

```proto
rpc DecideReturn(DecideReturnRequest) returns (DecideReturnResponse);
rpc ReportCashPaid(ReportCashPaidRequest) returns (ReportCashPaidResponse);
rpc ConfirmCashReceived(ConfirmCashReceivedRequest) returns (ConfirmCashReceivedResponse);
rpc CloseCashClaim(CloseCashClaimRequest) returns (CloseCashClaimResponse);

message DecideReturnRequest { string return_id = 1; ReturnDecision decision = 2; }
message DecideReturnResponse { OrderReturn return_request = 1; }
message ReportCashPaidRequest { string return_id = 1; }
message ReportCashPaidResponse { OrderReturn return_request = 1; }
message ConfirmCashReceivedRequest { string return_id = 1; }
message ConfirmCashReceivedResponse { OrderReturn return_request = 1; }
message CloseCashClaimRequest { string return_id = 1; string note = 2; } // note: 1 to 500 characters
message CloseCashClaimResponse { OrderReturn return_request = 1; }
```

The cash is named by the return and not by the undo: every undo with channel `SELLER_CASH` has a return (plan section 5), and the apps hold returns.

`OrderReturn`: `UndoMoneyState money_state = 17; // The cash of a decided return of an order never paid online; UNSPECIFIED otherwise.`
Comments that change: `can_escalate = 10`, `auto_refund_at = 11` (set for cash orders too), `valued_at = 15` ("when the refund of a cash return was decided"), `reason_code = 16`
and `CreateReturnRequestRequest.reason_code = 4` lose "not yet" only in `undo-record`, which does it.

## Descriptor and set tests

- New test file `contracts/platform/order/v1/undo_contract_test.go`: numbers and types of all of the above.
- `lifecycle_compat_test.go:462` lists existing RPCs and only refuses missing ones: no edit. Run `go test ./contracts/...` for the lists in `identity/v1/trust_legal_compat_test.go:267`
  and `referral/v1/q7_contract_compat_test.go:1029`.
- `TestAFixedSetDoesNotTravelAsText` (`fixed_sets_contract_test.go`) passes: every status, kind, channel and reason here is an enum, `note` is not a set.
- `edge/gateway/internal/edge/write_once_test.go`: the gateway embeds `UnimplementedOrderServiceHandler` (`order.go:14`), so the four RPCs answer 501 until `undo-record` routes them.

## Web contract (`packages/web/contract/src/views/orders.ts`)

- `getReturnStatusText` (line 229): `REFUND_DECIDED` -> `Đã chấp nhận hoàn tiền`. `enum-coverage.test.ts` walks the enum and is red until this exists.
- Three tables `BUYER_CASH_TEXT`, `SELLER_CASH_TEXT`, `STAFF_CASH_TEXT` of type `Record<CashState, string>`, `CashState` being the five cash values. A missing value does not compile.
  `{tiền}` is filled by the caller with the existing money formatter.

| State | Buyer | Seller | Staff |
|---|---|---|---|
| SELLER_OWES | Người bán cần trả bạn {tiền} tiền mặt | Trả {tiền} tiền mặt cho người mua, rồi bấm "Đã trả" | Người bán chưa trả |
| SELLER_SAYS_PAID | Người bán báo đã trả {tiền} | Chờ người mua xác nhận | Người bán báo đã trả |
| SELLER_OWES_RULED | Agora yêu cầu người bán trả bạn {tiền} | Agora yêu cầu bạn trả {tiền} cho người mua | Phải trả theo phán quyết |
| CASH_DONE | Đã xong khoản tiền mặt | Đã xong khoản tiền mặt | Đã xong |
| CASH_CLOSED | Agora đã đóng khoản tiền mặt này | Agora đã đóng khoản tiền mặt này | Agora đã đóng |

`CASH_DONE` does not say "đã nhận": after 7 days without a dispute nobody confirmed it.

## Decisions

- `REFUND_DECIDED` is written for online and cash returns in M2. Keeping `REFUNDED` for online returns until M5 would keep two final statuses for one process, which M2 is there to end.
- No `ReturnRejectReason` and no `reject_code`. The plan wants a code for every rejection (6.1) but C1 made no enum for it and only M5 shows it. The field is additive later.
