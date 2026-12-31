## Context

Numbers were read in this worktree at `a1e062e9d`; task 1.1 compares them again with `origin/main`. `P` = `contexts/payment/payment/internal`, `O` = `contexts/ordering/order/internal`. Names of the plan: G goods, S shop discount, F shipping, P platform voucher, X xu, T money, C commission, V = T + X,
A the part of V that paid goods, PG the part of P that paid goods (`plans/money-flows/plan.md` section 7).

`order.proto` imports `payment.proto`, and the Go package `orderv1` imports `paymentv1`. So `UndoMoneyChanged` cannot name a type of `order.proto`: the states of the answer are defined in `payment.proto`, and `order` maps them (`order-reads-answers`).

## The changes of the step and who owns what

| # | Change | Owner of | Needs |
|---|---|---|---|
| 1 | `payment-answers-contract` | contract, `undocalc`, `books`, migration payment 0007, the golden answers, the corpus of undos, the shared part of the in-memory stores | - |
| 2 | `undo-reconciliation` | in `payment`: the nightly comparison on the new books, its runbook | 1 |
| 3 | `balanced-ledger` | in `payment`: the wallet (balance, hold, payouts, fees, lists, settlement view, xu income, account status); labels and settlement cards | 1 |
| 4 | `undo-answers` | in `payment`: credits, undos, the answer to each, compensation; what is left of the old writers goes | 2, 3 |
| 5 | `transfer-answers` | in `payment`: transfers, money that comes late, the bank reference; the refund dialog of staff | 4 |
| 6 | `order-reads-answers` | `order`, gateway, `identity`, buyer and admin forms, alert rules | 1 |
| 7 | `old-books-removal` | the old tables, fields and docs | 5, 6 |

Two lanes run at each time: the one of `payment` (2 beside 3, then 4, then 5) and the one of `order` (6, from the first day to the last).

- **2 and 3** share no file except `FEATURES.yaml` of `payment`, where each has entries of its own.
- **2 comes before 4**, because `store/reconcile.go` and its tests are built on `Refund`, `RefundSums`, `RefundEntries` and `ApplyRefund`, which 4 removes: with the old comparison in place the package `store` would not compile. The new one reads tables of migration 0007 only, so it does not need the new writers.
- **3 comes before 4** and not beside it. Both are one Go package: the files of 4 call `insertLedgerOnce`, `entryByReference`, `LedgerEntry` and the in-memory ledger, which belong to the files of 3, and most tests of 4 read the wallet. Built apart, neither branch could show a green test run.
- **A helper goes with its last caller.** 2 and 3 leave every old function in place that a file or a test of 4 still calls. 4 removes them.
- **The whole test run** (`make check UNIT=payment`) is green at the end of 1, 4, 5 and 7. 2 changes the result of no test but its own. In 3 a test that writes through the old writers and reads the wallet is red until 4; its design names them. `go vet ./...` passes in both.
- **6** has only `contracts/event_types_contract_test.go` in common with 4 (each edits the list of its own service). It reads the golden answers of 1.

## `payment.proto`

```proto
enum UndoBookingState {
  UNDO_BOOKING_STATE_UNSPECIFIED = 0;
  UNDO_BOOKING_STATE_WAITING = 1; // only in order: no answer yet, or asked again
  UNDO_BOOKING_STATE_BOOKED = 2;  // final
  UNDO_BOOKING_STATE_REFUSED = 3; // nothing was booked, nobody was charged
}

// Where the money of an undo is that payment moves. UNSPECIFIED for an undo that the seller pays in cash.
enum UndoTransferState {
  UNDO_TRANSFER_STATE_UNSPECIFIED = 0;
  UNDO_TRANSFER_STATE_NOTHING_TO_SEND = 1;
  UNDO_TRANSFER_STATE_NOT_COLLECTED = 2;
  UNDO_TRANSFER_STATE_ON_THE_WAY = 3;
  UNDO_TRANSFER_STATE_PAID = 4;
  UNDO_TRANSFER_STATE_STUCK = 5;        // every try failed; staff decide
  UNDO_TRANSFER_STATE_PAID_BY_HAND = 6;
}

// Why payment refused an undo. Each of them is a fault to repair, never an outcome of business.
enum UndoRefusal {
  UNDO_REFUSAL_UNSPECIFIED = 0;
  UNDO_REFUSAL_INVALID_UNDO = 1;       // ids, kind, channel or parts do not fit together
  UNDO_REFUSAL_NO_SETTLED_PAYMENT = 2; // paid online according to order, no settled payment here
  UNDO_REFUSAL_SALE_MISMATCH = 3;      // the value of the order or its seller is another one here
  UNDO_REFUSAL_ABOVE_PAYMENT = 4;      // more money or xu than the payment has left
  UNDO_REFUSAL_ABOVE_RECEIPT = 5;      // the money received does not cover the transfer
}

// The answer to UndoDecided and UndoMoneyRepeated, and every later change of the same undo. Topic payment.events, key order id.
// The event id is new for every message. A reader applies an answer only when its version is above the last one it applied.
message UndoMoneyChanged {
  string undo_id = 1;
  string order_id = 2;
  int32 version = 3; // from 1, one more with every change
  UndoBookingState booking_state = 4;
  UndoRefusal code = 5; // set when REFUSED
  UndoTransferState transfer_state = 6;
  int64 commission_back = 7; // 0 until the sale is credited
  // What the seller's wallet got (above 0) or gave (below 0) for this undo so far, compensations by Agora included.
  int64 seller_net = 8;
  int64 late_money = 9; // money that arrived after an unpaid cancel and goes back
  google.protobuf.Timestamp changed_at = 10;
  bool cash_done = 11; // payment knows that the seller gave the buyer the cash of this undo
}
```

`cash_done` lets `order` see that the end of the cash arrived. A compensation of the cash by Agora hangs on that one message, and neither the version nor `seller_net` can tell: both also move for other reasons.

Also: `WALLET_TRANSACTION_TYPE_COMPENSATION = 12` ("Agora pays the seller back what an undo cost him, or takes that back"), `GetOrderSettlementResponse.compensation = 11` (int64, may be 0; the comments of `net` and of the RPC name it), `ProviderRefund.bank_reference = 13`,
`ResolveProviderRefundRequest.bank_reference = 4` ("required for PAID_BY_HAND, 1 to 64 characters").

## `order.proto`

```proto
enum UndoMoneyState {  // existing: four values more, copies of payment
  UNDO_MONEY_STATE_ON_THE_WAY = 9;
  UNDO_MONEY_STATE_PAID = 10;
  UNDO_MONEY_STATE_STUCK = 11;
  UNDO_MONEY_STATE_PAID_BY_HAND = 12;
}

message UndoDecided {  // existing
  int64 platform_voucher_goods = 31; // the part of platform_voucher that paid goods; the rest paid shipping
}

// The same undo again, for payment only, when no answer came or money is still on its way.
// Topic order.events, key order id, event id "undo-money-repeated:<undo_id>:<ask>".
message UndoMoneyRepeated {
  UndoDecided undo = 1;           // the body of the first event, byte for byte
  int32 ask = 2;                  // 1, 2, 3 per undo
  UndoMoneyState money_state = 3; // as order has it now; payment reads CASH_DONE and CASH_CLOSED from it
}

// RetryUndoBooking asks payment about an undo again. For a user with refund.decide, audited first as order.undo_retry. A REFUSED undo
// goes back to WAITING; every other one keeps its state and is asked about too. Never books anything itself. NOT_FOUND for an unknown undo.
rpc RetryUndoBooking(RetryUndoBookingRequest) returns (RetryUndoBookingResponse);

message RetryUndoBookingRequest { string undo_id = 1; }
message RetryUndoBookingResponse {
  string undo_id = 1;
  platform.payment.v1.UndoBookingState booking_state = 2; // after the call
}

message OrderMoney {  // existing
  repeated UndoMoney undos = 13;                     // every undo, cancels included, by seq
  google.protobuf.Timestamp returns_closed_at = 14;  // when OrderReturnsClosed was written
}
message UndoMoney {
  string undo_id = 1;
  int32 seq = 2;
  UndoKind kind = 3;
  UndoChannel channel = 4;
  UndoBearer borne_by = 5;
  int64 before_value = 6;
  int64 goods_value = 7;
  int64 shipping_value = 8;
  int64 money = 9;
  int64 xu = 10;
  int64 platform_voucher = 11;
  int64 platform_voucher_goods = 12;
  bool all_goods_undone = 13;
  platform.payment.v1.UndoBookingState booking_state = 14;
  int32 answer_version = 15;
  UndoMoneyState money_state = 16;
  google.protobuf.Timestamp decided_at = 17;
}
message GetUserObligationsResponse {  // existing
  int32 open_refunds = 4; // undos that payment has not booked, and for the buyer those whose money is on its way or stuck
}
```

The comment of `UNDO_BEARER_AGORA` becomes "payment compensates the seller". The one of `OrderReturnsClosed` gets "or cancelled and every undo of it is booked".

**Why one new field of `UndoDecided` is enough.** `payment` has to book each undo from its own event, so that a refused or late one never shifts the others. Money, xu and the voucher are in the event. Two things were missing:
- Commission back is `Share(C, goods_undone, A) - Share(C, goods_undone - goods_value, A)`. When vouchers paid all goods, A is 0 and the undo that closes the goods returns the whole C. That is exactly the undo with `platform_voucher_goods > 0`: PG = G - S > 0 then goes back whole, once. `all_goods_undone` cannot tell, it stays true afterwards.
- For a lost cash parcel the compensation is G - S. A + PG = G - S always, so it is `goods_value + platform_voucher_goods` of the undo; after an earlier undo only the rest, so the seller is never paid twice for the same goods.

## `undocalc`

`Parts` gets `GoodsVoucher int64`, the first summand of `Voucher` in `Decide` and `Undone`. `contracts/testdata/undo-vectors.json` gets `goods_voucher` in every `want`. `O/store/undo.go` keeps it as `Undo.VoucherGoods`, `O/events/undo.go` sends it; the six golden files get the field.

## Migration `contexts/payment/migrations/payment/0007_books.up.sql`

```sql
CREATE TABLE ledger_batches (
    batch_id            TEXT PRIMARY KEY,
    kind                TEXT NOT NULL CONSTRAINT ledger_batches_kind_check CHECK (kind IN ('sale', 'cod_sale', 'undo', 'cod_undo',
                            'compensation', 'compensation_cash', 'compensation_back', 'payout', 'payout_back', 'fee')),
    seller_id           TEXT NOT NULL CHECK (seller_id <> ''),
    order_id            TEXT NOT NULL DEFAULT '',
    reference_id        TEXT NOT NULL CHECK (reference_id <> ''),
    commission_rate_bps INTEGER NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT ledger_batches_order_check CHECK ((order_id = '') = (kind IN ('payout', 'payout_back', 'fee')))
);
CREATE INDEX ledger_batches_seller_idx ON ledger_batches (seller_id, created_at DESC, batch_id DESC);
CREATE INDEX ledger_batches_reference_idx ON ledger_batches (reference_id);
CREATE INDEX ledger_batches_order_idx ON ledger_batches (order_id) WHERE order_id <> '';
CREATE INDEX ledger_batches_created_idx ON ledger_batches (created_at);

CREATE TABLE ledger_entries (
    batch_id TEXT NOT NULL REFERENCES ledger_batches (batch_id),
    account  TEXT NOT NULL CONSTRAINT ledger_entries_account_check CHECK (account IN ('seller', 'buyer_money', 'bank', 'commission',
                 'xu_cost', 'voucher_cost', 'fee', 'compensation')),
    owner_id TEXT NOT NULL,
    order_id TEXT NOT NULL DEFAULT '',
    amount   BIGINT NOT NULL CHECK (amount <> 0),
    PRIMARY KEY (batch_id, account, owner_id),
    CONSTRAINT ledger_entries_owner_check CHECK ((account = 'seller') = (owner_id <> ''))
);
CREATE INDEX ledger_entries_seller_idx ON ledger_entries (owner_id, order_id) INCLUDE (amount) WHERE account = 'seller';

CREATE FUNCTION ledger_batch_is_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    id TEXT;
BEGIN
    SELECT batch_id INTO id FROM ledger_entries WHERE batch_id IN (OLD.batch_id, NEW.batch_id)
        GROUP BY batch_id HAVING SUM(amount) <> 0 LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'ledger batch % does not sum to 0', id USING ERRCODE = 'check_violation', CONSTRAINT = 'ledger_entries_balance_check';
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER ledger_entries_balance_check AFTER INSERT OR UPDATE OR DELETE ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ledger_batch_is_balanced();

CREATE TABLE payment_undos (
    undo_id                TEXT PRIMARY KEY,
    order_id               TEXT NOT NULL,
    seller_id              TEXT NOT NULL,
    payment_id             VARCHAR(64) REFERENCES payment_transactions (id),
    transfer_id            TEXT REFERENCES provider_refunds (id),
    return_id              TEXT NOT NULL DEFAULT '',
    seq                    INT NOT NULL,
    kind                   TEXT NOT NULL,
    channel                TEXT NOT NULL,
    borne_by               TEXT NOT NULL,
    before_value           BIGINT NOT NULL,
    asked_value            BIGINT NOT NULL,
    goods_value            BIGINT NOT NULL,
    shipping_value         BIGINT NOT NULL,
    money                  BIGINT NOT NULL,
    xu                     BIGINT NOT NULL,
    platform_voucher       BIGINT NOT NULL,
    platform_voucher_goods BIGINT NOT NULL,
    order_value            BIGINT NOT NULL,
    goods_paid             BIGINT NOT NULL,
    goods_undone           BIGINT NOT NULL,
    all_goods_undone       BOOLEAN NOT NULL,
    state                  TEXT NOT NULL,
    code                   TEXT NOT NULL DEFAULT '',
    transfer_state         TEXT NOT NULL DEFAULT '',
    cash_state             TEXT NOT NULL DEFAULT '',
    late_money             BIGINT NOT NULL DEFAULT 0,
    commission_back        BIGINT NOT NULL DEFAULT 0,
    seller_net             BIGINT NOT NULL DEFAULT 0,
    version                INT NOT NULL DEFAULT 1,
    decided_at             TIMESTAMPTZ NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT payment_undos_state_check CHECK ((state = 'booked' AND code = '') OR (state = 'refused' AND code IN
        ('invalid_undo', 'no_settled_payment', 'sale_mismatch', 'above_payment', 'above_receipt'))),
    CONSTRAINT payment_undos_transfer_state_check CHECK (transfer_state IN
        ('', 'nothing_to_send', 'not_collected', 'on_the_way', 'paid', 'stuck', 'paid_by_hand')),
    CONSTRAINT payment_undos_cash_state_check CHECK (cash_state IN ('', 'cash_done', 'cash_closed')),
    CONSTRAINT payment_undos_booked_check CHECK (state = 'refused' OR (
        kind IN ('cancel', 'return', 'goodwill') AND channel IN ('provider', 'seller_cash', 'none') AND borne_by IN ('seller', 'agora')
        AND LEAST(before_value, goods_value, shipping_value, money, xu, platform_voucher, late_money, commission_back) >= 0
        AND money + xu = goods_value + shipping_value AND platform_voucher_goods BETWEEN 0 AND platform_voucher
        AND goods_undone BETWEEN goods_value AND goods_paid AND before_value + money + xu <= order_value
        AND (channel = 'seller_cash') = (transfer_state = ''))),
    CONSTRAINT payment_undos_payment_check CHECK (state = 'refused' OR (
        (channel <> 'provider' OR payment_id IS NOT NULL) AND (channel <> 'seller_cash' OR payment_id IS NULL)
        AND (transfer_state <> 'not_collected' OR payment_id IS NULL)
        AND (late_money = 0 OR (channel = 'none' AND payment_id IS NOT NULL AND transfer_id IS NOT NULL))))
);
CREATE INDEX payment_undos_order_idx ON payment_undos (order_id, seq);
CREATE INDEX payment_undos_payment_idx ON payment_undos (payment_id) WHERE payment_id IS NOT NULL;
CREATE UNIQUE INDEX payment_undos_transfer_idx ON payment_undos (transfer_id) WHERE transfer_id IS NOT NULL;

ALTER TABLE provider_refunds
    ADD COLUMN bank_reference VARCHAR(64) NOT NULL DEFAULT '';
```

`payment_id` names the payment that gives something back. It is set for every booked undo with the channel PROVIDER, and for NONE only when a settled or late payment goes back. It is empty for cash, for a cancel that only closed an open payment or found none, and for a refused undo.

Down: drop in reverse order. No constraint asks for the reference here: the running version records a refund paid by hand without one. `transfer-answers` adds `provider_refunds_by_hand_check` in its own migration, together with the code that asks for the reference.

What differs from section 5 of the plan, and why:

| Plan | Here | Why |
|---|---|---|
| `ledger_batches.undo_id` | `reference_id` | payouts and fees need one too. It is the undo id for every batch of an undo, the order id for a sale, the payout id, the reference of a fee |
| no seller, no rate | `seller_id`, `commission_rate_bps` | a batch whose seller entry is 0 has no `SELLER` row and would belong to nobody; the rate of a sale must survive a change of the setting |
| `provider_refunds.version` | on the undo | `order` reads one version per undo |
| list of columns of `payment_undos` | longer | booking, answer and repeat need seq, sums, transfer, the state of the cash and what was answered |
| REFUSED rows | parts not checked | an undo that does not add up must be stored to be answered |

## Package `P/books`

```go
type Account string // Seller, BuyerMoney, Bank, Commission, XuCost, VoucherCost, Fee, Compensation
type Kind string    // the ten kinds of the CHECK; a test compares both
type Line struct{ Account Account; Amount int64 }
type Batch struct {
	ID                              string
	Kind                            Kind
	SellerID, OrderID, ReferenceID  string
	RateBps                         int32
	Lines                           []Line // without zeros, sum 0, one line per account
}

type Sale struct {
	OrderID, SellerID                string
	Money, Xu, Voucher, Commission   int64
	RateBps                          int32
	Cash                             bool // money is what the courier or seller took; it never enters the ledger
}
type Undo struct {
	ID, OrderID, SellerID                          string
	Kind                                           orderv1.UndoKind
	Channel                                        orderv1.UndoChannel
	BorneBy                                        orderv1.UndoBearer
	Before, OrderValue                             int64
	Goods, Shipping, Money, Xu, Voucher, VoucherGoods int64
	GoodsPaid, GoodsUndone                         int64
	AllGoodsUndone                                 bool
}

func CommissionAmount(base, rateBps int64) int64   // moved from store/commission.go
func (s Sale) Batch() (Batch, bool)                // false: nothing to write
func (u Undo) CommissionBack(commission int64) int64
func (u Undo) Batch(commission int64) (Batch, bool)
func (u Undo) EndsOrder() bool                     // borne by the seller, Before + Goods + Shipping = OrderValue, AllGoodsUndone
func (u Undo) Compensation(cost int64) (Batch, bool)
func (u Undo) CompensationCash() (Batch, bool)
func (u Undo) CompensationBack(paid int64) (Batch, bool)
func PayoutBatch(payoutID, sellerID string, amount int64) Batch
func PayoutBackBatch(payoutID, sellerID string, amount int64) Batch
func FeeBatch(sellerID, reference string, amount int64) Batch

var ErrUnbalanced, ErrBatchConflict error
// Write stores b once. A batch with the same id and the same content is left alone (false); other content is ErrBatchConflict.
func Write(ctx context.Context, tx pgx.Tx, b Batch) (created bool, err error)
```

`Write` checks lines and sum, inserts the batch with `ON CONFLICT (batch_id) DO NOTHING`, then the entries in one statement. A conflict reads the stored batch back and compares seller, order, reference and lines.
A test of the package `store` walks the Go sources and allows `INSERT INTO ledger_batches` and `INSERT INTO ledger_entries` in `P/books` only, and no `UPDATE` or `DELETE` of either anywhere.

### Keys and signs

| Kind | Key | SELLER | Counter accounts |
|---|---|---|---|
| `sale` | `sale:<order_id>` | T + X + P - C | COMMISSION +C, BUYER_MONEY -T, XU_COST -X, VOUCHER_COST -P |
| `cod_sale` | `sale:<order_id>` | X + P | XU_COST -X, VOUCHER_COST -P |
| `undo` | `undo:<undo_id>` | -(money + xu + voucher) + commission back | BUYER_MONEY +money, XU_COST +xu, VOUCHER_COST +voucher, COMMISSION -commission back |
| `cod_undo` | `undo:<undo_id>` | -(xu + voucher) | XU_COST +xu, VOUCHER_COST +voucher |
| `compensation` | `<undo_id>:compensation` | +cost | COMPENSATION -cost |
| `compensation_cash` | `<undo_id>:compensation-cash` | +money | COMPENSATION -money |
| `compensation_back` | `<undo_id>:compensation-back`, the undo that ended the order | -paid | COMPENSATION +paid |
| `payout` | `payout:<payout_id>` | -amount | BANK +amount |
| `payout_back` | `payout:<payout_id>:back` | +amount | BANK -amount |
| `fee` | `fee:subscription:<reference>` | -amount | FEE +amount |

The keys of a compensation and of a payout are the ones agreed with logistics and in the plan. The undo itself gets the prefix `undo:`, because a refund id may hold `:`: without it the undo `rpc:X:compensation` of a refund id `X:compensation` would have the key of the compensation of `rpc:X`, and one of the two would vanish. Undo ids start with `cancel:`, `return:` or `rpc:`, so no key of one row of the table can be a key of another one.

A line of 0 is left out; a batch without lines is not written. BANK is credited at the request of a payout, as the wallet is debited then: a report about the bank has to take off the payouts that are still open.

**When is an order credited?** A cash sale has a batch only when it has xu or a platform voucher. So a batch is not the mark: an online order is credited when the batch `sale:<order_id>` exists, a cash order when `cod_sales` has its row. `undo-answers` and `undo-reconciliation` use this rule.

### Worked numbers

G 477000, S 30000, F 32000, P 50000, X 37000, T 392000, C 22350, A 397000. Each row sums to 0.

| Batch | SELLER | COMMISSION | VOUCHER_COST | XU_COST | BUYER_MONEY | COMPENSATION |
|---|---|---|---|---|---|---|
| sale | +456650 | +22350 | -50000 | -37000 | -392000 | |
| return of 82396 | -88135 | -4638 | +10377 | +7106 | +75290 | |
| goodwill of 20000 after it | -21393 | -1126 | +2519 | +1725 | +18275 | |
| return of the rest, 294604 and 32000 | -347122 | -16586 | +37104 | +28169 | +298435 | |
| sum | 0 | 0 | 0 | 0 | 0 | |
| the same goodwill borne by Agora: its compensation | +21393 | | | | | -21393 |
| taken back by the return of the rest | -21393 | | | | | +21393 |
| cash sale, cash return of 82396 | +87000, then -17483 | | -50000, +10377 | -37000, +7106 | | |
| cash sale of 100000 without xu and voucher; goodwill of 20000 borne by Agora, its cash done | +20000 | | | | | -20000 |
| taken back by the cash return of the rest, 80000 (no batch of its own) | -20000 | | | | | +20000 |
| cancel of an order of 100000 + 30000 that a voucher of 130000 paid | -125000 | -5000 | +130000 | | | |

## What the other changes find ready

**Golden answers.** `P/events/undo_money.go` has `BuildUndoMoneyChanged(eventID string, m *paymentv1.UndoMoneyChanged) (outbox.Row, error)`: event type `platform.payment.v1.UndoMoneyChanged`, aggregate `Payment`/order id. It takes the message and no type of the store. `P/events/testdata/undo_money_{booked,refused,cash,late}.golden.json` are its output: BOOKED and ON_THE_WAY with commission back 4638 and net -88135; REFUSED with ABOVE_PAYMENT; a cash undo borne by Agora with `cash_done`; NONE with late money 392000. `order` reads them in its tests.

**A corpus of undos, for the seam.** The property "`payment` refuses no decision of `order`" needs the calculation of `order`, and `PlanUndo` is in an `internal` package that `payment` cannot import. A copy in `payment` would prove nothing. So `order` writes what it decides and `payment` books it:

- `contracts/testdata/undo-series.json`: 100 random orders, each with the sale (goods, shop discount, shipping, platform voucher, xu, money, paid online or cash) and the `UndoDecided` bodies in the order of their decision, without the lines of the order.
- The producer test is in the package of the event builder, `O/events/undo_series_test.go`. It plans with `store.PlanUndo`, builds with `BuildUndoDecidedOutboxRow`, sets the times to a fixed one and compares with the file; `UPDATE_GOLDEN=1` writes it, as the golden test of the checkout does today. It fails when a kind of order has fewer than 5 series: vouchers that pay all goods, that pay everything, xu only, cash with and without xu and voucher, an unpaid cancel, a claim that was cut by a goodwill refund, a cancel after the order was fully undone with a goodwill refund of Agora in it.
- The consumer test is `P/settlement/order_seam_test.go` in `undo-answers`.
- `UNDO_SERIES_FILE` names another file for both tests, and `UNDO_SERIES` the number of orders, so that 60000 orders can be run once without a large file in the repository.

**One in-memory ledger.** `P/store/fake/books.go`:

```go
type memoryBooks struct { // guarded by the mutex of InMemoryLedgerRepository
	batches  map[string]books.Batch
	order    []string        // batch ids as written
	released map[string]bool // order ids
}

func (m *memoryBooks) write(b books.Batch) (created bool, err error) // the rules of books.Write
func (m *memoryBooks) ofSeller(sellerID string) []books.Batch
func (m *memoryBooks) ofOrder(orderID string) []books.Batch
```

`InMemoryLedgerRepository` gets the field `books *memoryBooks` and its constructor fills it. Nothing reads it in this change. `balanced-ledger` reads from it, `undo-answers` writes to it, and neither has a map of its own. A test runs the same calls against `memoryBooks` and `books.Write`.

## What moves without a change

So that `balanced-ledger` and `undo-answers` have files of their own: `OrderSettlementView` and `OrderSettlement` from `P/store/settlement.go` to `P/store/order_settlement.go`, `GetOrderSettlement` from `P/rpc/wallet_ledger.go` to `P/rpc/order_settlement.go`, and the wiring of `CommissionAmount` to `books`.

## Web contract

- `views/ledger-labels.ts`: COMPENSATION "Agora bù khoản hoàn". A value without a label does not compile.
- `views/orders.ts`: `CashState` leaves out the four new states, so that no app takes a provider refund for cash. A test walks all values.

## Decisions

- Refusals have five codes and no "other": a database fault is not a refusal, it is retried.
- "No receipt" is `ABOVE_RECEIPT`: nothing was received.
- `UndoMoneyRepeated` holds the whole first event and not a copy of its fields, so "the same body" cannot drift.
- `UndoProgressed` does not change. `payment` knows the bearer and the money from its own row; the version and codes of plan section 8 come with the stages (M5).
