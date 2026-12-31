## Context

The numbers below were checked against `origin/main` at `168eef894` and against `feat/logistics-service` at `a651b257e`. Logistics holds `CancelReason` 9 to 12, `Order.delivered_at` 34 and `OrderShipped` 7 to 14; the
value 7 of `UndoActor` is reserved for `UNDO_ACTOR_DELIVERY` of its wave 1. Nothing here touches them. The branch has to take `origin/main` before the build, because `typed-codes` changed `promotion.proto`,
`referral` and `promotion` there.

## Enums

```proto
enum UndoKind {              // existing: add the last line
  UNDO_KIND_GOODWILL = 3;    // the seller or staff gave money back without a request
}

enum UndoBearer {            // new, after UndoChannel
  UNDO_BEARER_UNSPECIFIED = 0;
  UNDO_BEARER_SELLER = 1;
  UNDO_BEARER_AGORA = 2;     // refused until payment can compensate the seller
}

enum ReturnKind {            // new, after ReturnDecision
  RETURN_KIND_UNSPECIFIED = 0;
  RETURN_KIND_GOODS = 1;       // the buyer sends goods back
  RETURN_KIND_REFUND_ONLY = 2; // money without goods; until buyers can ask for it, only a goodwill refund of a cash order writes one
}
```

## The RPC (`OrderService`, after `CloseCashClaim`)

```proto
// CreateGoodwillRefund gives back a part of an order without a request of the buyer. Allowed for the seller of the order and
// for a user with payment.refund, whose call is audited first. The caller chooses refund_id: a repeat with the same order, amounts and
// bearer answers the stored refund, any other use of the id is ALREADY_EXISTS. FAILED_PRECONDITION with reason ORDER_NOT_REFUNDABLE,
// REFUND_ABOVE_REST (metadata goods_left, shipping_left), CANCEL_ORDER_INSTEAD or BEARER_NOT_AVAILABLE.
rpc CreateGoodwillRefund(CreateGoodwillRefundRequest) returns (CreateGoodwillRefundResponse);

message CreateGoodwillRefundRequest {
  string order_id = 1;
  string refund_id = 2;       // 1 to 64 characters of [A-Za-z0-9._:-]
  int64 goods_amount = 3;     // order value: money plus xu; integer VND
  int64 shipping_amount = 4;  // the sum of both is above 0, neither is negative
  string note = 5;            // 1 to 200 characters, kept with the refund
  UndoBearer borne_by = 6;    // UNSPECIFIED means SELLER
}
message CreateGoodwillRefundResponse {
  string undo_id = 1;         // rpc:<refund_id>
  int64 money = 2;
  int64 xu = 3;
  UndoChannel channel = 4;
  string return_id = 5;       // set when the seller owes the money in cash
}
```

Two amounts and not one, because plan section 7 rule 3 lets the person choose the part. Adding the split later would change what a repeated refund id means.

## Events

```proto
message UndoDecided {         // existing
  // undo_id = 1: comment becomes "cancel:<order_id>, return:<return_id> or rpc:<refund_id>"
  // return_id = 7: "set for RETURN, and for GOODWILL with channel SELLER_CASH"
  // all_goods_undone = 26: "false for a goodwill refund when vouchers paid all goods: the buyer keeps them"
  // asked_value = 28: "for GOODWILL equal to value"
  UndoBearer borne_by = 30;
}

message OrderReturnsClosed {  // existing
  bool all_goods_undone = 4;  // an undo of the order took back all its goods. Never derived from amounts: vouchers may have paid all goods
}

// A return got a status, its first one included. Topic order.events, key order id, event id "return-changed:<return_id>:<status>",
// where <status> is the lower-case word of the value. A return never gets a status twice.
message ReturnChanged {
  string return_id = 1;
  string order_id = 2;
  string buyer_id = 3;
  string seller_id = 4;
  ReturnStatus status = 5;
  ReturnStatus previous_status = 6; // UNSPECIFIED for a new return
  ReturnKind kind = 7;
  UndoActor actor = 8;
  ReturnReason reason_code = 9;     // UNSPECIFIED when the buyer sent none
  int64 refund_amount = 10;         // what was asked for, in order value: money plus xu
  int64 goods_amount = 11;
  int64 shipping_amount = 12;
  google.protobuf.Timestamp changed_at = 13;
}

// The cash of an undo moved. Topic order.events, key order id, event id "undo-progressed:<undo_id>:<money_state>".
message UndoProgressed {
  string undo_id = 1;
  string order_id = 2;
  string buyer_id = 3;
  string seller_id = 4;
  string return_id = 5;
  UndoMoneyState money_state = 6;
  UndoMoneyState previous_money_state = 7;
  int64 money = 8;                  // the cash the seller owes or owed
  int64 xu = 9;                     // the xu that Agora returned with the decision
  google.protobuf.Timestamp changed_at = 10;
}
```

The fields of plan section 8 that are missing here (`version`, `stage`, `deadline_at`, `lines`, `cash_debt`, codes) have no writer in M3. A state repeats only from M4 on, when a stuck transfer can go again; the
version comes with it and joins the event id.

## Other messages

- `OrderReturn`: `ReturnKind kind = 18; // what the return is about; REFUND_ONLY has no goods`.
- `RefundedReturn`: `string undo_id = 3; // the refund key. return_id is empty for a goodwill refund`. `payment` compares by it.
- `Order.direct_refunded_amount = 29` keeps its number. Its comment becomes "the value of the goodwill refunds of the order".

## Web contract (`packages/web/contract/src/views/orders.ts`)

`RETURN_KIND_TEXT: Record<Exclude<ReturnKind, ReturnKind.UNSPECIFIED>, string>`: GOODS "Trả hàng", REFUND_ONLY "Hoàn tiền thiện chí". `ViewOrderReturn.kind`, filled by `mapReturn`; UNSPECIFIED is read as GOODS. A screen reads the word through `getReturnKindText`, which gives "Chưa xác định" for a kind that the build does not know.
When buyers can ask for money only (M6), the word follows the kind of the undo.

## What `order` prepares

Two small changes in `contexts/ordering/order`, here because more than one later change needs them and they are built side by side:

- `ListOrderMoney` fills `undo_id` of every refunded return: `store/order_money.go` reads `id` of the undo, `rpc/order_money.go:102` sets it. `payment` compares by it from `undo-executors` on and would otherwise report every refunded return as missing.
- `internal/events/undo_contract_test.go` writes `testdata/undo_decided_{cancel_provider,cancel_none,return_provider,return_cash}.golden.json` with `testkit.MatchGoldenEvent`, from the order of `goldenOrder()`. `analytics` reads the first in the place of
  `order_cancelled_paid`. `goodwill-refund` adds the two of a goodwill refund.

## Tests

- New `contracts/platform/order/v1/goodwill_contract_test.go`: numbers and types of all of the above, no typed text in the two events, no `Order` in the response.
- `undo_contract_test.go`: the value GOODWILL, field 30. `returns_closed` in its present descriptor test: field 4. `checkout_compat_test.go:481` and `lifecycle_compat_test.go` list the fields of `OrderReturn`: field 18.
- `contracts/fixed_sets_contract_test.go` passes: kind, bearer, status and channel are enums, `note` is not a set.
- The gateway embeds `UnimplementedOrderServiceHandler`, so the new RPC answers 501 until `goodwill-refund`. `TestEveryContractRPCIsEitherRoutedOrInternal` refuses an RPC that is neither routed nor internal, so
  `platform.order.v1.OrderService/CreateGoodwillRefund` joins `internalRPCs` in `edge/gateway/internal/edge/rpc_classification_test.go`; `goodwill-refund` takes it out with the forwarder. M2 did the same for its RPCs.

## Decisions

- `ReturnRequested` and `ReturnSettledOutside` are replaced in M3 and not kept until M5. The plan lets the old events of `order` go in this step, and each is the only source of a notice, so their successors have to exist.
  The successors carry facts only; the stage that M5 adds is a new field.
- One event for every status of a return, although M3 has one reader for `PENDING` only. An event that is written for some statuses would need a new name in M5.
