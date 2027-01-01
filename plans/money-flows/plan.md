# Money flows: one undo, one calculation, one status

Status: APPROVED to build on 2026-12-31 with the proposals of section 13. The owner's words: "làm đi báo bên session kia làm luon". The owner did not go through D1 to D9 one by one, so each can still be changed before its step.
Written against `origin/main` at `8dfcc8dcd`. Every finding comes from reading code; none was reproduced. Three reviewers attacked the first version on 2026-12-31 (states, money, build order); a fourth reader checked the corrected text; this version holds the corrections of both rounds. The decision is argued in [ADR-0029](../../docs/adr/0029-order-decides-every-undo.md).
Drawings for reading: [design.html](design.html).

It has to fit two other drafts of the same day: logistics (ADR-0028, `plans/logistics`) and typed codes (`plans/typed-codes`). Section 12 lists what changes in them.

## 1. What the owner asked for

"Patch the money flows and centralise them, so that refunds, returns and feedback are uniform. Give me one common system design and how to apply it. Go deep into the design, do not wait for code."
Feedback means the status and the messages that buyer, seller and staff get.

**Goal.** Whatever undoes a sale, the same service decides it, the same function computes it, the same record carries it, and three people read the same status.

**Failure would be** a new layer beside the old paths, or a screen that still says "refunded" before the money moved.

## 2. What is wrong today

| # | Finding | Where |
|---|---|---|
| 1 | A return is announced as refunded with the asked amount before `payment` books it. `payment` may apply less, or 0 without any event | `contexts/ordering/order/internal/events/return.go:46`, `contexts/payment/payment/internal/store/refund.go:139-147,277` |
| 2 | Two owners of "how much may still go back". `order` counts open returns, `payment` does not know them | `contexts/ordering/order/internal/store/direct_refund.go:108`, `contexts/payment/payment/internal/store/refund.go:124` |
| 3 | An online return and a COD return are two processes: other service that computes, other events, tables and final status | `contexts/payment/payment/internal/payment/settlement.go:101`, `contexts/ordering/order/internal/store/cod_return.go:44` |
| 4 | An open dispute does not hold the seller's money | `contexts/ordering/order/internal/store/returns_closed.go:20` |
| 5 | A ruling for the buyer on "settled outside" changes nothing | `contexts/ordering/order/internal/events/dispute.go:108` |
| 6 | A failed transfer to the buyer reads "Đang chuyển tiền về", and nobody is alerted | `packages/web/contract/src/views/payment.ts:77`, `contexts/payment/payment/internal/payment/provider_refund.go:77` |
| 7 | Approvals, rejections, rulings, staff cancels and payouts tell nobody. A seller is told of no cancel at all | `contexts/messaging/notification/internal/events/order.go:189` |
| 8 | A voucher comes back when an unpaid or COD order is cancelled, and is lost when a paid one is | `contexts/ordering/order/internal/store/order_status.go:104` |
| 9 | A return has no lines, so stock cannot come back and nobody knows which goods were returned | `contracts/platform/order/v1/order.proto:546` |
| 10 | A full direct refund leaves the order PAID and shippable | `contexts/ordering/order/internal/store/direct_refund.go:45` |
| 11 | A payout ends when staff click "done": no bank reference, no failed transfer | `contexts/payment/payment/internal/store/payout_tx.go:112` |
| 12 | The runbook asks finance to correct a balance; no ledger type allows it | `docs/runbooks/reconciliation.md:42`, `contexts/payment/migrations/payment/0001_init.up.sql:194` |
| 13 | Two rounding rules for the same share | `packages/go/pkg/refundsplit/refundsplit.go:8`, `contexts/payment/payment/internal/store/commission.go:29` |

**Sound, and kept:** receipt first, the provider port and its sweep, the seller lock, the booking transaction of a refund, holds until the returns close, the outbox, the owed marks with their sweeps.

## 3. The design in one page

```
  WHY                         HOW MUCH                      MOVE                        TELL
  cancel, return, ruling,     undo                          payment: money, wallet      stage
  goodwill, parcel            one row, one function,        promotion: xu, voucher      one status for buyer,
        │                     one cap, in order             listing: stock              seller and staff
        └────────────────────▶      │                              ▲   │                    ▲
                                    └──── UndoDecided, RPCs ───────┘   └── results ─────────┘
```

1. **One record.** Everything that takes back a sale, whole or in part, becomes an **undo** (Vietnamese: *phiếu hoàn*). It is written once and its amounts never change.
2. **One decider.** `order` decides every undo under the lock of the order row. It has the prices, the lines, the open returns and the status.
3. **One calculation.** The package `undocalc`. No screen and no other service splits an amount.
4. **One executor per kind of value.** `payment` moves money, `promotion` xu and vouchers, `listing` stock. They execute and answer; they never change an amount.
5. **One status.** `order` computes a **stage** from the claim, the undo and the answers. Screens and notices read the stage.

**The rule that keeps it honest:** *decided*, *booked* and *arrived* are three facts with three words. "Đã hoàn" is allowed only for the third.

### Why this and not another way

| Way | Why not |
|---|---|
| `payment` decides everything (money core) | It would need copies of lines, open returns, fault and voucher policy. The check of a return against the order would leave the order lock |
| A new after-sale service | Cancel plus undo, cap plus claim, release plus "nothing open" are one transaction each. ADR-0026 point 3 refuses that cut without a replacement, and the replacement would be a second copy of the claim in `order` |
| Patch only the messages | Fixes 1, 6 and 7. Two caps, two COD processes and silent rulings stay, and logistics wave 3 adds three more special cases |

Its price: `order` grows, and staff cannot start a refund while `order` is down (today they can). Leave this design when a person other than the owner of `order` answers for refunds; the undo has its own id, so it can move.

## 4. Who owns which fact

| Fact | Owner | Change |
|---|---|---|
| Order status, claim, its lines and deadlines | `order` | lines are new |
| That value goes back, how much, in which parts, who bears it | `order` | direct refunds move here from `payment` |
| Money received, refund booked, transfer, wallet, hold, payout, debt, correction | `payment` | correction and debt are new |
| Commission: rate, amount, how much of it goes back | `payment` | same |
| Xu balance and expiry; use and return of a voucher | `promotion` | a used voucher can come back |
| Stock | `listing` | part of a reservation can come back |
| Conversation, evidence and ruling of a dispute | `engagement`, later `cases` (N-43) | may award a part |
| Parcel, cash of a COD parcel | `logistics` (draft) | never decides an undo |
| Stage | `order`, computed at read | joined in web pages today |
| Words | one table per enum in `packages/web/contract` | as `plans/typed-codes` rule 4 says |

Payouts, corrections, debts and money that fits no order are **not** undos. They stay in `payment` and share only the notices, the staff area and the rule about words.

## 5. The records

Amounts are integer VND, 1 xu = 1 VND, *value* = money + xu.

### order_db

```
orders            + goods_paid, shipping_paid            -- A and SH of section 7, fixed at placement
                  + undone_goods, undone_shipping
                  + CHECK (0 <= undone_goods <= goods_paid AND 0 <= undone_shipping <= shipping_paid)   -- the caps
                  - direct_refunded_amount, xu_release_owed

order_items       + goods_value          -- what was really paid for this line, fixed at placement

order_returns     the CLAIM: what a buyer asks for. No money parts any more
                  + kind GOODS | REFUND_ONLY, reason_code, request_key (unique per order)
                  + goods_amount, shipping_amount     -- reserved while the claim is open
                  + reject_code, reject_note, decide_at, goods_back_at, version
                  - cash_part, xu_part, voucher_part, valued_at, xu_return_owed, auto_refund_at
order_return_lines   (return_id, order_item_id) PK, quantity > 0

order_undos       the DECISION
  id              PK: cancel:<order_id> | return:<return_id> | rpc:<refund_id>    -- the refund keys of today
  order_id, seq   UNIQUE (order_id, seq)
  kind            CANCEL | RETURN | GOODWILL
  return_id       UNIQUE when set; always set when channel = SELLER_CASH; dispute_id
  actor           BUYER | SELLER | STAFF | SYSTEM | DISPUTE | DELIVERY | ENFORCEMENT
  reason_code, fault BUYER | SELLER | AGORA, borne_by SELLER | AGORA
  channel         PROVIDER | SELLER_CASH | NONE          -- the decided way of the money part
  before_value, value, goods_value, shipping_value, money, xu, platform_voucher
                  CHECK (value = money + xu AND value = goods_value + shipping_value)
  booking_state   WAITING | BOOKED | REFUSED             -- for EVERY undo: did payment do its books?
  money_state     where the money is, section 6.2
  answer_version, answer_code, commission_back, seller_net, late_money    -- copied from the answer of payment
  xu_state        NONE | OWED | RETURNED;  xu_returned, xu_expired
  stock_state     NONE | OWED | RETURNED | WRITTEN_OFF | WAITING_SELLER
  version, decided_at, updated_at
order_undo_lines  (undo_id, order_item_id) PK, quantity, goods_value, counts_as_undone, restock_quantity (0..quantity)

order_dispute_holds  return_id, dispute_id, order_id, opened_at, confirmed_at, closed_at
                     UNIQUE (return_id) WHERE closed_at IS NULL
```

Rule for units, under the order lock: per line, units in open claims + units in undos <= quantity.
A unit counts as **undone** only when the undo gives back all that the cap of section 7 rule 2 allows for it. A REFUND_ONLY claim by an amount has no lines. When a ruling awards less than that cap, `counts_as_undone` is false: the units cannot be claimed again, but they never make shipping due and do not count for `all_goods_undone`. Undone goods that reach A (A > 0) close the goods all the same.
States and answers are the only fields of an undo that change after it is written.

**As built (M6).** `order` migration `0013_return_lines`, `listing` migration `0006_reservation_returns`, none in `payment`.

| Table | Built |
|---|---|
| `order_items` | + `position`, `goods_value`, `reservation_id`. `position` and `goods_value` are filled for older orders, `reservation_id` where a reservation of the order matches the line, else empty. A bundle line and a plain line of one listing are two lines with two reservations, and the order of the lines decides the rounding |
| `order_returns` | + `request_key`, unique per order. Older claims for goods became `refund_only`, as they have no lines |
| `order_return_lines`, `order_undo_lines` | new; `restock_quantity` is empty until the seller answers |
| `order_undos` | + `asked_value`, `stock_state` (`none`, `waiting_seller`, `owed`, `returned`, `written_off`; only a return is not `none`), `stock_state_at` |
| `listing` `reservation_returns` | new: the units of a committed reservation that came back, one row per reservation and return key |

Not built: `order_undos.reason_code` and `fault` (the claim has the reason and the fault follows from it), `dispute_id`, `order_returns.decide_at`, `goods_back_at`, `reject_note`, `version`. A cancel has `stock_state` `none`: its reservations carry their own state and sweep.

### payment_db

```
payment_undos     replaces payment_refunds and cod_share_reversals
                  undo_id PK, order_id, seller_id, kind, channel, borne_by,
                  money, xu, platform_voucher, goods_value, shipping_value, state BOOKED | REFUSED, code, version
provider_refunds  + version, bank_reference (required when paid by hand)
payout_requests   + bank_reference, failure_code, sent_at; new status FAILED

ledger_batches    batch_id PK (natural key), kind, order_id, undo_id, created_at
                  written first; when it exists, no entry of the batch is written again
ledger_entries    replaces wallet_ledger; append-only
                  batch_id, account, owner_id ('' for Agora, never NULL), order_id, amount <> 0
                  UNIQUE (batch_id, account, owner_id); the sum of every batch is 0
cash_debts        undo_id PK, seller_id, amount, closed_at      -- cash of a COD order that a ruling told him to pay
wallet_adjustments  id, idempotency_key, seller_id, order_id, amount <> 0, reason_code, note, corrects_batch_id,
                    requested_by, approved_by <> requested_by          -- as specified for M8
seller_debts      seller_id, opened_at, cause_batch_id, peak_amount, closed_at; one open row per seller
```

**Accounts.** Plus means "gains or is owed".

| Account | Meaning |
|---|---|
| `SELLER` | the wallet, one owner each |
| `BUYER_MONEY` | the other side of money that came in, or goes back, through the provider |
| `BANK` | payouts, repayments |
| `COMMISSION`, `XU_COST`, `VOUCHER_COST`, `FEE`, `ADJUSTMENT`, `COMPENSATION` | Agora's own side, which has no row today |
| `SHIPPING`, `SHIPPING_SUBSIDY`, `COD_CASH` | with logistics wave 3 |

What Agora earned and paid for sales, and what it holds for sellers, becomes a sum per account. Money that was never credited to a sale (late, unmatched) has no batch; it is counted from `unmatched_money` and its transfers.

**Held money without a list of types.** Held = for each order that is not released, the sum of its `SELLER` entries, never below 0, **plus the open `cash_debts` of the seller**. Today the query names the credit types (`ledger.go:283`), so each new type could be withdrawn at once.
An adjustment about an order carries its `order_id`, so it is held and released with the order.

**As built (M4).** `payment_undos`: `undo_id`, `order_id`, `seller_id`, `payment_id`, `transfer_id`, `return_id`, `seq`,
`kind`, `channel`, `borne_by`, `before_value`, `asked_value`, `goods_value`, `shipping_value`, `money`, `xu`,
`platform_voucher`, `platform_voucher_goods`, `order_value`, `goods_paid`, `goods_undone`, `all_goods_undone`, `state`,
`code`, `transfer_state`, `cash_state`, `late_money`, `commission_back`, `seller_net`, `version`, `decided_at`,
`created_at`, `updated_at`. `ledger_batches`: `batch_id`, `kind`, `seller_id`, `order_id`, `reference_id`,
`commission_rate_bps`, `created_at`. `ledger_entries`: `batch_id`, `account` (`seller`, `buyer_money`, `bank`,
`commission`, `xu_cost`, `voucher_cost`, `fee`, `compensation`), `owner_id`, `order_id`, `amount`.
`provider_refunds` + `bank_reference`.

**As built (M8).** `payout_requests` adds `transfer_code`, `failure`, `reject_reason`, `approved_by`, `approved_at`,
`paid_at`, `unclaimed`, `version`, `updated_at`. New tables: `wallet_adjustments`, `wallet_adjustment_items`,
`reconciliation_amounts`, `seller_debts`, `erased_accounts`. `provider_refunds` adds `version`, and the ledger has the
account `adjustment`.

**Open.** A release that got lost is sent again by hand. An undo that is wrong itself needs a release of `order` and a
one-off command. Xu and stock are not compared yet.

### Elsewhere

- `listing_db`: `reservation_returns (reservation_id, return_key) PK, quantity`; the sum never exceeds the reservation.
- `engagement`: `CreateDispute` requires `return_id`; a complaint without a return is a support request (N-43).
- `promotion_db`: voucher reservation `committed -> released` for a service call, which gives the use back; `xu_returns.expired`, and a repeated `ReturnXu` answers the stored result.
- `engagement_db`: `disputes` + `awarded_value`, `version`.
- `notification_db`: + `audience` BUYER or SELLER, `code`, `params`.

## 6. States

### 6.1 Claim (`order_returns.status`)

```
PENDING ──approve / 72 h──▶ APPROVED ──refund now / decide_at──▶ REFUND_DECIDED   writes the undo
   │                          │   └──goods not handed over in 7 days──▶ CLOSED    logistics wave 3
   └──────────reject──────────┴──▶ REJECTED ──ruling for the buyer──▶ REFUND_DECIDED
```

- `REFUNDED` becomes `REFUND_DECIDED`, because that is all it ever meant. `SETTLED_OUTSIDE` goes: a COD return ends in the same status, and whether the cash arrived is on the undo.
- `decide_at` = approval + 72 h for online **and** COD. From logistics wave 3 it counts from `goods_back_at`.
- A rejection needs a code. A ruling is one transaction from any open or rejected state (today two, and a rejection between them is lost).
- The value of a claim stays reserved while it is PENDING, APPROVED, or REJECTED and still open to a dispute. So a ruling always fits.

### 6.2 Booking and money of an undo

Two questions, two states. **Booking** says whether `payment` did its books; every undo has it, also COD, unpaid and value 0.

```
WAITING ──▶ BOOKED
   │  ▲
   ▼  │ staff: try again (audited), after the cause is repaired
 REFUSED                nothing was booked, nobody was charged; queue and alert at once
```

**Money** says where the money part is.

```
PROVIDER     TO_SEND ──booked──▶ ON_THE_WAY ──▶ PAID
                                     │  ▲
                                     ▼  │ retry
                                   STUCK ──▶ PAID_BY_HAND                 booked, but the transfer failed

SELLER_CASH  SELLER_OWES ──seller──▶ SELLER_SAYS_PAID ──7 days, no open dispute──▶ CASH_DONE
                  │                        │
                  └──ruling for the buyer──┴──▶ SELLER_OWES_RULED ──▶ CASH_DONE     only when the buyer confirms
                                                       └──▶ CASH_CLOSED            staff, with a reason

NONE         NOT_COLLECTED ──late money found──▶ ON_THE_WAY                money part 0: NOTHING_TO_SEND
```

- The buyer may confirm the cash from every open state, and staff may close it from SELLER_OWES and SELLER_OWES_RULED.
- The buyer may dispute from SELLER_OWES 3 days after the approval, as today (the system decides after 72 h, so at once when nobody decided earlier), and from SELLER_SAYS_PAID for 7 days.
- The 7 days stand still while a dispute hold of the return is open. A ruling for the seller, or a closed dispute, moves SELLER_SAYS_PAID to CASH_DONE. A ruling for the seller on SELLER_OWES moves it to CASH_CLOSED.
- A ruling for the buyer that itself writes the undo of a COD return (from PENDING, APPROVED or REJECTED) starts it in SELLER_OWES_RULED, never in SELLER_OWES.
- SELLER_OWES_RULED, however it was reached, tells `payment`, which writes a row in `cash_debts` with the money part. CASH_DONE and CASH_CLOSED close it.
- PROVIDER states and the booking are copies of `payment`, applied only when the answer is newer. The cash states belong to `order`.

### 6.3 Payout

```
PENDING ──staff approve──▶ PROCESSING ──transfer code──▶ COMPLETED
   └──reject──▶ REJECTED        └──▶ FAILED ◀──bank sends it back──┘
```

"Covered" and "not banned" are checked at PENDING to PROCESSING. REJECTED and FAILED give the money back once, with the key `payout:<id>:back`. A new try is a new request, so a wrong account number is never sent again.
A payout that the bank sends back after its owner was erased goes to `ADJUSTMENT` under the same key and into the staff queue, not into a wallet without an owner.

As built (M8): FAILED is reached from PROCESSING with one of the codes 1 to 5 (`ACCOUNT_NOT_FOUND`, `ACCOUNT_CLOSED`,
`NAME_MISMATCH`, `BANK_REFUSED`, `NOT_SENT`) and from COMPLETED with `RETURNED_BY_BANK` only. A rejection is possible only
from PENDING. The money of an erased owner stands with Agora, in the list of unclaimed money.

### 6.4 When the seller's money becomes free

All of these, in one update under the order lock:

- the order is COMPLETED and its return window is over;
- no claim is PENDING or APPROVED, and none was REJECTED less than 7 days ago;
- **no dispute hold is open;**
- **every undo of the order is BOOKED**, and none is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED.

A cancelled order is released when its undo is booked, otherwise a compensation on it would be held for ever.

**How a dispute holds without a race.** Opening a dispute already asks `order` whether it may be opened (`contexts/community/engagement/internal/rpc/disputes.go:57`). That read becomes `OpenDisputeHold(return_id, dispute_id)`: check and hold in one transaction of `order`.
The hold belongs to the return. When storing the dispute fails and the buyer tries again, the new try takes over the hold that was never confirmed. `DisputeChanged(OPEN)` confirms it.
A hold without a confirmation is never dropped by time alone, because the message may only be late: after 24 h it raises an alert, and staff close it after looking (`CloseDisputeHold`, audited).

### 6.5 Deleting an account

Today only orders and returns block it. In addition: for both sides an undo that is not BOOKED and an open dispute hold; for the seller an undo in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED; for the buyer one in ON_THE_WAY or STUCK. Erasure also masks `reject_note`.

## 7. One calculation

Package `packages/go/pkg/undocalc`, grown from `refundsplit`, with golden vectors in `contracts/testdata/undo-vectors.json`.

| Name | Meaning |
|---|---|
| G | sum of the lines after bundle discount |
| S, F, P | shop discount, shipping fee, platform voucher |
| X, T | xu, money paid: T = G + F - S - P - X |
| V = T + X | what the buyer gave, the most that can go back |
| SH = min(F, V), A = V - SH | shipping part and goods part of V |
| PG = min(P, G - S), PS = P - PG | the part of the platform voucher that paid goods, and the part that paid shipping |
| C | commission taken |

One rounding function: `Share(part, done, whole) = floor(part * done / whole)`, and the whole part when done reaches whole. **Every amount is the difference of two cumulative shares**, so any series of undos ends at exactly the whole.
**When the whole is 0** (vouchers paid all goods, or everything) the share is 0 until the undo that closes that part, and then the whole part. The goods part is closed by the cancel or by the return that takes the last unit. The shipping part is closed only by an undo for which shipping is due (rule 3); a return out of a change of mind leaves PS with the seller. Such an undo may have value 0 and is still written and booked.

1. **Lines.** At placement A is spread over the lines by their share of G. Returning q units of a line takes `Share(line, before + q, Q) - Share(line, before, Q)`.
2. **Cap for goods** = min(asked, A - goods undone - goods reserved by *other* open claims).
3. **Cap for shipping** = min(asked or due, SH - shipping undone - shipping reserved by *other* open claims). Due: a cancel always; a return when after it every unit of the order counts as undone (section 5) and the fault is not the buyer's (D2). Goodwill: the person chooses. Until lines come (M6), a return is asked by amount: goods first, then shipping, whatever the reason.
4. **value** = goods + shipping. **xu** = share of X over V. **money** = value - xu.
5. **Platform voucher** = share of PG over A for the goods + share of PS over SH for the shipping. The buyer does not get it; the seller gives it back.
6. **Commission back** = share of C over A, driven by goods only. Today a refund of shipping gives commission back although shipping never paid any.
7. **Seller**, only against a credit that exists:

| Channel | Seller's wallet |
|---|---|
| PROVIDER | - value - voucher + commission back |
| SELLER_CASH | - xu - voucher (the cash was never in the wallet) |
| NONE, and late money | nothing |

   When the sale is not credited yet, `payment` books the undo, starts the transfer, and writes the seller's batch together with the later credit, as it does today. No credit, no batch, and no debt.
   From logistics wave 3 the shipping fee is credited to `SHIPPING`; then the shipping part and its voucher are taken from there and not from the seller.
8. **Borne by Agora.** The undo stays the same. A second batch, `SELLER` + / `COMPENSATION` -, gives the seller back what it cost him; for SELLER_CASH the xu and voucher part is written with the booking (batch `<undo_id>:compensation`) and the cash part when `UndoProgressed` reports CASH_DONE (batch `<undo_id>:compensation-cash`); CASH_CLOSED pays none. If a later undo that Agora does not bear ends the whole order, it also takes back these goodwill compensations.
   A parcel lost or damaged by Agora follows the same rule: the compensation is what this undo cost the seller, so without an earlier undo he ends at G - S - C (D4), and with an earlier goodwill at the same amount as after a delivery. One exception: a lost COD parcel was never credited, so there the compensation is G - S. Neither is ever taken back.

`all_goods_undone` is a field of the events, decided by units (or by goods undone = A when A > 0). Nobody compares amounts to find it out.

### Example, paid online

3 x 99,000 and one bundle item 180,000: G = 477,000, S = 30,000, F = 32,000, P = 50,000, X = 37,000. So T = 392,000, V = 429,000, A = 397,000; the lines are worth 247,188 and 149,812; C = 5% of 447,000 = 22,350. The seller is credited 456,650.

| Undo | Goods | Shipping | Money | Xu | Voucher | Commission back | Seller |
|---|---|---|---|---|---|---|---|
| 1. Return one of three | 82,396 | 0 | 75,290 | 7,106 | 10,377 | 4,638 | -88,135 |
| 2. Goodwill 20,000 | 20,000 | 0 | 18,275 | 1,725 | 2,519 | 1,126 | -21,393 |
| 3. Return the rest, seller's fault | 294,604 | 32,000 | 298,435 | 28,169 | 37,104 | 16,586 | -347,122 |
| Sum | 397,000 | 32,000 | **392,000** | **37,000** | **50,000** | **22,350** | **-456,650** |

The seller ends at 0. In undo 3 the lines are worth 314,604; the cap takes off the 20,000 already given, and the quote shows that before the buyer sends the form.

| Batch | SELLER | COMMISSION | VOUCHER_COST | XU_COST | BUYER_MONEY | Sum |
|---|---|---|---|---|---|---|
| Sale credited | +456,650 | +22,350 | -50,000 | -37,000 | -392,000 | 0 |
| Undo 1 | -88,135 | -4,638 | +10,377 | +7,106 | +75,290 | 0 |

- **Everything returned out of a change of mind** (no shipping back): the seller keeps exactly the shipping fee, 32,000. Spread over V as today he would keep 34,063.
- **Same order by COD, undo 1:** the same parts. The seller owes the buyer 75,290 in cash, 7,106 xu come back at once, the wallet loses 7,106 + 10,377 = 17,483. No commission.
- **Parcel lost, after logistics wave 3:** credited 424,650, undone 424,650, compensated 424,650. The buyer gets everything.
- **Voucher paid it all** (goods 100,000, shipping 30,000, voucher 130,000): V = 0, credit 125,000. A cancel has value 0, takes the voucher of 130,000 back, returns 5,000 commission, and the seller ends at 0.

A script computed these tables and ran 200,000 random orders, half of them with vouchers that pay all goods, undone unit by unit with random goodwill and cancels in between: money, xu, voucher and commission always closed exactly and no part was negative. The script is not the Go code.

**As built (M6).**
- The value of each line is fixed once (`undocalc.Spread`) and stored; `Calc.WithLines` computes from the stored values.
- A claim for goods names lines and no amount; its value is computed again at the decision. A claim without goods (REFUND_ONLY) names an amount of goods and no lines and never includes the shipping fee, also not by a ruling.
- Shipping is due on a claim for goods when after it every unit counts as undone and the fault is not the buyer's; `OTHER` is the buyer's fault. A ruling gives it whatever the reason.
- While a claim without goods is pending, approved or decided, no return of goods can be asked on the order (`CLAIMED_WITHOUT_GOODS`).
- What other open claims reserve is taken off from a new claim, a goodwill refund and a ruling on a rejected claim, not at the decision of an open one.
- A rejected claim reserves nothing, except on a cash order: there a goodwill refund leaves free the goods that a ruling on the largest rejected claim could still give, never the shipping fee. A ruling on a rejected claim gives what is still free and waits while open claims hold all the goods.
- The sum of all undos still never passes what the buyer gave.

## 8. Contracts

### Events

| Event | Topic, key | Carries | Read by |
|---|---|---|---|
| `UndoDecided` | order.events, order | all fields of the undo, its lines, order value and goods value, goods and shipping undone so far, `all_goods_undone`, `sale_paid_at` | payment, analytics, notification |
| `UndoProgressed` | order.events, order | undo id, version, stage, previous stage, money, xu, `money_state`, `channel`, `deadline_at`, actor, payment method, which party acted and which account is erased; `borne_by`, `cash_debt`, `xu_returned`, `xu_expired` and a code wait for M7 | notification; payment (the cash part of a compensation when `money_state` is CASH_DONE) |
| `ReturnChanged` | order.events, order | return id, version, status, previous status, actor, codes, amounts, lines, `deadline_at` | notification, logistics |
| `UndoMoneyChanged` | payment.events, order | undo id, version, booking state, money state, `commission_back`, `seller_net`, `late_money`, code | order |
| `PayoutChanged`, `SellerBalanceChanged`, `UnmatchedMoneyChanged` | payment.events, seller; for `UnmatchedMoneyChanged` the id of the money | ids, amount, state, code, version | notification |
| `DisputeChanged` | engagement.events, order | ids, status, ruling, `awarded_value`, version; no free text | order, notification |

**As built (M7).** `DisputeChanged` has one reader, `order`: `notification` hears of a dispute through the stage of `order`. `UndoProgressed` has no field `cash_debt`: `money` and `money_state` say it. The event also says `whole_award`, so that `order` does not derive it.

- `payment` answers **every** `UndoDecided`, also when no money moves. It books the exact amounts or answers REFUSED with a code. It never applies less in silence.
- `order` asks again with `UndoMoneyRepeated`, the same body, read only by `payment`: 10 minutes after the decision without an answer, then every 24 h while the money is ON_THE_WAY or STUCK. An undo that is BOOKED is answered with its present state and nothing is booked again. An undo that was REFUSED is checked again from the start: `payment` books it or refuses it again, updates its row and answers with the next version. `RetryUndoBooking` sets the undo to WAITING and sends this same event. So a lost answer heals within a day without a manual redrive.
- `OrderCancelled` stays the fact about the order; `payment` stops reading it. `OrderReturnsClosed` gets `all_goods_undone`, for `referral`.
- `analytics` takes corrections from `UndoDecided` only, and only when `sale_paid_at` is set. Its handler of `OrderCancelled` goes in the same release, or a cancelled sale is subtracted twice.

### RPCs

| RPC | Who | Note |
|---|---|---|
| order `QuoteUndo` | buyer, seller, staff | the same function as the decision; forms show it and compute nothing. The seller sees value and voucher part; the commission that comes back is known after booking, because `order` never calls `payment` |
| order `CreateReturnRequest` | buyer | + lines, kind, reason code, request key |
| order `DecideReturn` | seller, `return.decide` | approve, reject or refund now; replaces `UpdateReturnStatus` |
| order `CreateGoodwillRefund` | seller, `payment.refund` | replaces `payment.RefundPayment`. Only when the buyer has paid: `paid_at` is set, or a COD order is COMPLETED (from logistics wave 1: delivered). Refuses the whole rest of an order not yet shipped: cancel it. On a COD order it writes, in the same transaction, a claim of kind REFUND_ONLY that is already REFUND_DECIDED (request key = refund id, no lines), and the undo carries its `return_id`, so the buyer can dispute the cash |
| order `ReportCashPaid`, `ConfirmCashReceived`, `CloseCashClaim` | seller; buyer; `return.decide` | COD |
| order `RecordGoodsBack` | seller | units that can be sold again |
| order `ListOrderUndos`, `ListUndoWork` | parties, `return.view` or `refund.view`; `ListUndoWork` by queue with `return.view` or `refund.view` | stage, parts, deadline, `allowed_actions`; staff queues |
| order `RetryUndoBooking`, `CloseDisputeHold` | `refund.decide`, `dispute.decide` | sections 6.2 and 6.4 |
| order `OpenDisputeHold` | service `engagement` | section 6.4 |
| payment `ResolvePayout` | `payout.decide`, staff only, never the own payout | approve, paid, failed with code, reject with code |
| payment `CreateAdjustment`, `ListAdjustments` | new `wallet.adjust` | names the reconciliation item or the wrong batch |
| payment `ListReconciliationItems` | `wallet.adjust` | the open items of the nightly comparison |
| payment `ListSellerDebts` | `wallet.view` | the open debts, with the money of open payouts |
| payment `GetOrderStatement` | a seller who has something of the order in the books, `payment.view` | all entries of an order, COD too; replaces `GetOrderSettlement` |
| promotion `ReleaseReservation` (extended), listing `ReturnStock` | service `order` | keys: a shop voucher has the order id, a platform voucher `platform:<checkout_id>`; stock the undo id |

Staff actions are audited first and fail closed, as today. No new synchronous call between services appears; `order` never calls `payment`.

### Deleted

`RefundPayment`, `UpdateReturnStatus`, `PaymentRefunded`, `ReturnRequested`, `ReturnRefunded`, `ReturnSettledOutside`, `OrderRefundRecorded`, `CodPlatformShareReversed`, `DisputeResolved`, `GetOrderSettlement`; the tables `order_direct_refunds`, `payment_refunds`, `cod_share_reversals`, `wallet_ledger`, and the unused `seller_wallets` and `wallet_transactions`.

Contract changes of a step are additive and go first. Deletions are the last PR of a step, after a search finds no caller in `apps`, `edge/gateway` and `e2e`, with named exceptions in `contracts/buf.yaml` and reserved numbers. `REFUND_DECIDED` gets a new number.

## 9. Feedback

### How it is produced

1. `order` computes `UndoStage`, an enum in the proto, at read. One function, one table test.
2. `ListOrderUndos` returns the stage, the parts, the deadline and `allowed_actions` for the caller. The apps drop their copies of the rules.
3. `UndoProgressed` and `ReturnChanged` carry the same stage. `notification` stores a code and parameters, never a sentence: `NotificationCode` of `plans/typed-codes` is the one mechanism, and the stages are entries in it.
4. Words are one table per reader in `packages/web/contract`: `Record<UndoStage, string>`. A stage without a text does not compile.
5. One formatter: `75.290đ và 7.106 xu`.

### Which word when

| Fact | Word |
|---|---|
| decided | "đã chấp nhận hoàn", "sẽ" |
| booked | "đang chuyển" |
| confirmed by the provider, or by hand with a reference | "đã về" |
| said by the seller | "người bán báo" |

### Stages

**Bold** also sends a notice. Whoever clicked gets no notice about the own click.

| Stage | Buyer | Seller | Staff |
|---|---|---|---|
| RETURN_WAITING_SELLER | Đã gửi yêu cầu. Người bán trả lời trước {hạn} | **Yêu cầu trả hàng {số}. Trả lời trước {hạn}** | list |
| RETURN_WAITING_GOODS (wave 3) | **Đã chấp nhận. Gửi hàng trước {hạn}** | Chờ hàng về | count |
| REFUND_SCHEDULED | **Đã chấp nhận. Hoàn {tiền} và {xu} chậm nhất {hạn}** | Tự động hoàn lúc {hạn}; **notice when the timer approved it** | – |
| RETURN_REJECTED | **Người bán từ chối: {lý do}. Khiếu nại trước {hạn}** | Đã từ chối | – |
| RETURN_CLOSED (wave 3) | **Đã đóng vì chưa gửi hàng** | **Đã đóng** | – |
| IN_DISPUTE | Agora đang xem xét | **Người mua khiếu nại**; "{số} của đơn đang tạm giữ" only when that is above 0 | queue, by age |
| REFUND_BOOKING | **Đã chấp nhận hoàn {tiền} và {xu}** | **Đơn {mã} hoàn {số}: {lý do}** | alert after 15 min |
| MONEY_ON_THE_WAY | {tiền} đang được chuyển về {phương thức} | Ví đã trừ {số} | – |
| MONEY_STUCK | **Tiền về chậm hơn dự kiến. Agora đang xử lý, bạn không cần làm gì** | Đã trừ ví, không cần làm gì | queue and alert |
| REFUND_REFUSED | as MONEY_STUCK | Agora đang kiểm tra khoản hoàn này, ví chưa bị trừ | queue and alert |
| MONEY_PAID | **{tiền} đã về {phương thức}** | Đã hoàn xong | bank reference |
| SELLER_OWES_CASH | **Người bán cần trả bạn {tiền} tiền mặt. Chưa nhận? Khiếu nại từ {ngày}** | **Trả {tiền} cho người mua, rồi bấm "Đã trả"** | queue, by age |
| SELLER_SAYS_PAID | **Người bán báo đã trả {tiền}. Chưa nhận? Báo trước {hạn}** | Chờ người mua xác nhận | – |
| SELLER_OWES_RULED | **Agora yêu cầu người bán trả {tiền}** | **Agora yêu cầu bạn trả {tiền}. {tiền} trong ví bị giữ đến khi xong** (D3) | queue |
| CANCELLED_NOT_COLLECTED | **Đơn đã hủy: {lý do}. Bạn chưa bị thu tiền** | **Đơn {mã} đã hủy: {lý do}. Đừng gửi hàng** | – |
| UNDO_DONE | {xu} đã về, dùng đến {ngày} | Đã xong | – |

- Facts that add a line and not a stage: xu that expired, a voucher that came back or did not, the reason of a compensation, money that came after the order expired.
- Money without an undo uses the same way: payout approved, paid, failed or rejected with the reason; money of an order released; debt opened with its cause and closed; correction; money that fits no order sent back.
- One event may create several notices, one per reader, in the one transaction with the duplicate mark. The type MONEY cannot be switched off. The seller app gets its own inbox.
- Staff get no personal notices. They get one area "Hoàn và trả" with queues, counts and age, and alerts.
- A read that fails says "Chưa tải được", never "chưa có yêu cầu".

### As built in M5

| Plan | Here | Why |
|---|---|---|
| a seller hears of every cancel | not of an online order that was never paid | he was never told that it exists (`N/events/order.go:121`) |
| the seller hears of an approval by the timer | also of one by staff | the same: he did not do it himself |
| "Bạn chưa bị thu tiền" for every unpaid cancel | only for COD and for an order that vouchers paid; else "Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền, tiền sẽ được trả lại đủ." | `order` knows only that it heard of no payment. The bank of the buyer may have taken the money seconds before |
| MONEY_PAID names the payment method | not when staff paid by hand | that is a bank transfer, made because the way back was closed |
| CASH_CLOSED has no row | stage and notices for both | staff ended a debt between them |
| REFUND_REFUSED "as MONEY_STUCK" | one notice 111 per undo for both | the buyer has nothing to do either way |
| "{xu} đã về, dùng đến {ngày}" | "đã được trả vào tài khoản xu", with a link to the xu page | `ReturnXu` names no end date, and old xu can expire at once. The xu page shows both |
| `UndoProgressed` carries borne_by, cash_debt, xu_returned, xu_expired, code | not added | nobody reads them before M7 |
| a line about the voucher | left out | `order` does not know what `promotion` did with it |

### As built in M8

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

### As built in M7

| Plan | Here | Why |
|---|---|---|
| "{số} của đơn đang tạm giữ" | no number, and only for an order paid online | `order` does not know the amount in the wallet |
| "{tiền} trong ví bị giữ" | "tới {tiền}" | a smaller wallet holds less |
| a stage for SELLER_OWES_RULED in M7 | the stage exists since M5; M7 adds its notices | – |
| a notice when the seller reports cash during a dispute | none | the stage does not change; the card says it, and a rejected dispute tells it with 7 full days |
| a notice for every ruling | none for a ruling for the buyer that finds nothing or waits | the record on the dead-letter topic tells staff |

## 10. Every flow on the design

| Flow | Undo | Money | Rest |
|---|---|---|---|
| Buyer cancels, unpaid; payment expired | CANCEL, NONE | payment voids the open payment | all xu, voucher, stock, flash units back |
| Buyer cancels, paid; staff cancel; banned seller | CANCEL, PROVIDER | all that is left | same; voucher back (D1) |
| Money arrives after the cancel | the undo stays; its money moves from NOT_COLLECTED to ON_THE_WAY | each receipt goes back with its own transfer key, as today; the undo shows the first, a further one is money that fits no order | the buyer is told |
| Return, online, whole or part | RETURN, PROVIDER | by lines | seller says what can be sold again (D7) |
| Return, COD | RETURN, SELLER_CASH | the seller pays the buyer in cash | xu at once, platform share taken back |
| Not received, small damage | claim REFUND_ONLY, then RETURN | by an amount | no stock |
| Refund by seller or staff | GOODWILL | up to what is left and not reserved | staff choose who bears it (D5) |
| Dispute won, whole or part | the undo of that return; by COD it starts in SELLER_OWES_RULED | awarded value | hold closed |
| Dispute won on cash that is owed or said to be paid | no new undo: SELLER_OWES_RULED | the same amount in the wallet is held until paid (D3) | counts for the COD flag |
| Dispute lost, closed | none | rejected claim: reservation freed; cash said to be paid: CASH_DONE | hold closed |
| Parcel came back (logistics wave 1) | CANCEL by DELIVERY | PROVIDER or NONE | stock back |
| Parcel lost or damaged | CANCEL by DELIVERY, borne by Agora | the buyer gets all; compensation to the seller (wave 3) | stock written off |
| Payout failed | not an undo | back to the wallet once | seller told why |
| Correction | not an undo | one balanced batch with a reason | seller told |
| Seller in debt | not an undo | row with cause; closed by sales, repayment or write-off | seller told; list by age |

**Rights that follow the result.** The referral reward waits for `OrderReturnsClosed` and is void only when all goods were undone. "Has bought" means completed with something kept. Today a request alone voids the reward, and a full refund still counts as a purchase.

### How to add the next money flow

1. Does it take back a sale? Then it is an undo: add a reason code, its default fault and bearer, and one row to the table test "reason x payment method x order state".
2. Call `decideUndo` inside the transaction that changes the order. Never publish an amount from anywhere else.
3. No new event, table, sweep or ledger type. A new account only when a new party gains or pays.
4. If people must read something new, add a stage; the build then asks for its words for all three readers.
5. Does it not touch a sale? Then it is one balanced batch in `payment`, with a natural key and a `*Changed` event.

## 11. When something fails

| Race | What decides |
|---|---|
| Two refunds on one order | the order row lock, then the CHECK on `orders` |
| Goodwill against an open claim | the goods and the shipping of the claim are reserved |
| Undo before the seller's credit | booked, seller's batch written with the credit; no debt opens |
| Cancel against payment | the order row; late money goes back once per receipt and is reported on the undo |
| Rejection against a ruling | the ruling is one transaction from any open or rejected state |
| Dispute against the release of money | both need the order row; the hold is written before the dispute exists |
| Payout against a refund | the seller lock: the payout is refused, or a debt opens and is recorded |
| Answers out of order | only a newer version is applied |
| Double click | request key, undo id |

| Down | Still works | Waits | Fails |
|---|---|---|---|
| `payment` | cancel, claims, decisions, rulings | booking, wallet, transfer | payout, corrections |
| `promotion`, `listing` | everything | xu, voucher; stock | – |
| `engagement` | everything else | – | opening and ruling disputes |
| `order` | payouts, a stuck transfer | results | cancel, claims, **staff refunds (today they work)**, opening disputes |
| `notification` | every screen is right | notices | – |
| `audit` | actions of users | – | actions of staff |

**Reconciliation**, nightly, reports only: every undo has its booking with equal parts, and its batch when the sale was credited; the chain of undos has no gap; every batch sums to 0; provider part = transfer; xu and stock of undos = what `promotion` and `listing` recorded; a fully undone order leaves the seller 0, or the compensation of a parcel that Agora lost, or the shipping fee when it was not due; released orders agree on both sides; a completed payout has a transfer code, a failed one exactly one way back.
A missing message is repeated, a wrong wallet gets an adjustment, a wrong undo is a bug.

**Alerts:** undo not booked for 15 minutes; any REFUSED or STUCK; ON_THE_WAY for more than 3 days; dispute older than 5 days; hold without confirmation for 24 h.

As built (M8): the nightly check of the kept shipping fee is in `order_zero` of `payment`, for a cash order with its xu
and voucher part only.

**As built (M6).**

| Race or failure | What decides |
|---|---|
| The same claim sent twice | the request key: the stored claim is answered; other content is `REQUEST_KEY_TAKEN` |
| Two claims for one unit | the order row lock, then `RETURN_UNITS_TAKEN` |
| The seller answers for the stock twice | the same numbers change nothing, other numbers are `GOODS_BACK_RECORDED` |
| `listing` down when he answers | the return stays OWED; the sweep of `order` repeats the call with the undo id as key; alert `StockReturnOwed` after an hour |

The nightly stock comparison has the rule `returned_stock`: `listing` has at least the units of the returns that are RETURNED and at most those of the RETURNED and OWED ones. It looks at the orders that changed in its period, so a mark that clears 3 days or more after the last change is checked by hand (`docs/runbooks/alerts.md`). The kept shipping fee is not compared here; that is the rule `order_zero` of `payment`.

## 12. How to get there

Reader first, then writer, then delete. One draft PR per step, contract first, OpenSpec changes, each starting with its red test. Development data may be reset.

| Step | Content | Red first | Closes |
|---|---|---|---|
| M1 One calculation | the whole of `undocalc` with vectors (also V = 0 and A = 0) and its property test; `payment` and `order` take their rounding from it. The basis stays the whole value, because `payment` does not store which part of an order was goods | a partial refund takes the same voucher share online and by COD | 13 |
| M2 The undo | First `payment` learns to read `UndoDecided` and books it under the refund key of today in its present tables, with the parts of the event, so voucher and commission follow goods from here. Then `order` writes `order_undos` in cancel, return and COD, beside the old events. `DecideReturn` and the cash actions with their buttons; the cash states in the release rule; account deletion for the cash states of 6.5 | old and new event together refund once; a seller who stays silent about cash can still be disputed, and his money of that order is not released | 3 |
| M3 One decider | `CreateGoodwillRefund`; `order` returns the xu of every undo; voucher rule (D1); `referral` on `OrderReturnsClosed`; `analytics` and `notification` read the new events. Then `RefundPayment`, `PaymentRefunded` and the old events of `order` go. `DisputeResolved` stays until M7 | a goodwill refund cannot take the value of an open return; the xu of a cancelled paid order come back without `PaymentRefunded`; a full refund before shipping is refused | 2, 8, 10; the amount in 1 |
| M4 `payment` answers | `payment_undos`, balanced ledger, hold per order, `UndoMoneyChanged`, repeats, booking state and the release rule for it; from here `payment` refuses instead of applying less; account deletion also waits for BOOKED, ON_THE_WAY and STUCK; reconciliation, xu income and runbook on the new tables; payment findings 1, 3 and 4 below | an undo that was refused holds the money and can be tried again; COD undo before completion opens no debt | – |
| M5 Feedback | the stages that M2 to M4 can reach, `ListOrderUndos`, `QuoteUndo`, notices, seller inbox, staff area; payment findings 5 to 8 without the erased account | a test walks every stage and reader reachable so far | 6; the word in 1; 7 without rulings and payouts |
| M6 Lines | returns by line, refund only, restock | a unit cannot be returned twice | 9 |
| M7 Disputes | hold (also in account deletion), `DisputeChanged`, after which `DisputeResolved` goes, awarded value, ruling on cash with `cash_debts`, their stages and notices | an open dispute stops the release; a ruling after day 7 still changes the cash claim | 4, 5; rulings in 7 |
| M8 Seller's money | payout states, adjustments, debts, statement, their notices; payment finding 2 | a failed payout gives the money back once | 11, 12; payouts in 7 |

M1 to M5 go in this order. M6, M7 and M8 are independent of each other.
After M5 one can stop with true amounts, one process for online and COD and one status; findings 4, 5, 9 and the notices of rulings are then still open.

**As built (M6).** The changes `return-lines-contract`, `stock-comes-back-by-part`, `returns-name-their-lines`, `notices-of-lines` and `lines-in-the-apps`. Contracts are additive: nothing was removed. Deviations from this plan beyond the blocks in sections 5, 7 and 11:
- `analytics` keeps reading the sums of an undo, not its lines. "Units sold in 30 days" keep a returned unit until all goods of its order are back (`BACKLOG.md`).
- A goodwill claim has an empty request key: the id of its undo already holds the refund id.
- The codes 9, 107 and 109 name the units, and 120 and 121 are new.

**Findings on `payment` taken over from the typed codes audit** (2026-12-31, on the owner's word):

| # | Finding | Step |
|---|---|---|
| 1 | Sets of statuses and ledger types repeated by hand in SQL (`settlement.go:113,279`, `reconcile.go:68,88`, `ledger.go:286`); a set lives once in Go, and a test refuses raw words in SQL | M4 |
| 2 | An erased payout account is recognised by the text "Đã xóa" (`payout_queue.go:54`): a flag instead | M8, done |
| 3 | The ban check compares a cut enum name with "banned" (`events/account_status.go:75`): switch on the enum | M4 |
| 4 | Enums of the contract written again in the store, sources and types as plain strings | M4 |
| 5 | `PaymentRefund.reason` mixes system codes and typed text | M5; the undo has `reason_code` and a note |
| 6 | Refusals of `payment` without a reason code | M5 |
| 7 | Finished sentences in two responses | M3 and M5 |
| 8 | The raw error of the provider on the staff page | M5 |

M5 did findings 5 to 8, without the erased account. 5 and 7 were smaller than written: the free words could go from the contract without a new code.

**Logistics** (draft, already changed to follow this one): its wave 1 calls `decideUndo` (CANCEL, actor DELIVERY) in the cancel transaction; its wave 3 needs M4, M6 and M7.
**Typed codes:** its C1 comes before M2, because claims use `ReturnReason` and notices use `NotificationCode`. C2, C4, C7 and labels that no money step touches run beside M1 to M4, except the label of the provider error, which is M5 here. C3 takes what is left of the `order` SQL after M4. C5 for money notices and M5 are one piece of work.

**Transactions that change** are listed in ADR-0029.

## 13. Decisions for the owner

| # | Question | Proposal | Otherwise |
|---|---|---|---|
| D1 | Does a used voucher come back when an order ends before delivery? | Yes, however it was paid. It keeps its own end date. A platform voucher comes back only when **every** order of its checkout ended before delivery; until then the buyer is told that the share is lost | today's rule: lost once paid |
| D2 | Shipping fee back when a buyer returns everything out of a change of mind? | No; only when seller, delivery or Agora is at fault, or by a ruling. Legal should confirm | always |
| D3 | A COD seller ignores a ruling. What happens? | Until logistics wave 3: the same amount in his wallet, from any order, is held until the buyer confirms the cash or staff close it, and he is flagged. After it: Agora pays the buyer by bank and takes it from the wallet; that needs the buyer's bank account | nothing, as today. Holding only "the money of that order" would be empty, because COD cash never enters the wallet |
| D4 | What does Agora pay for a parcel it lost? | Goods minus commission, so the seller ends as after a sale | the full goods value, which pays better than a delivery |
| D5 | Who bears a goodwill refund by staff? | Staff choose each time, audited | always the seller |
| D6 | Second person for corrections and large refunds (N-46)? | Only the two fields now; switched on when a second person works on money | required from the start |
| D7 | Do returned goods go back on sale? | The seller says per line how many | automatically |
| D8 | Balanced ledger with Agora's own accounts? | Yes, in M4, because that step rewrites the table anyway and logistics wave 3 brings three more accounts | seller entries only; Agora's income stays a query |
| D9 | Order of work with logistics | M1 to M4, then logistics wave 1, then M5 to M8, then its waves 2 to 4 | logistics waves 1 and 2 first |

Settled by the owner on 2026-12-31 for M3:

- A goodwill refund by staff is borne by the seller until M4 can book it for Agora. Then staff choose each time (D5).
- Staff may refund a completed cash-on-delivery order from the admin order page. The seller is told that he owes the cash.
- After a full return, only an order that the invitee completes after the return window of the first one earns the referral reward.
- A goodwill refund has no time limit. The wallet of the seller can go below 0.

Settled by the owner on 2026-12-31 for M4:

- A seller whose parcel Agora lost gets back what the undo cost him. For an order paid online that includes the shipping fee until logistics wave 3 credits the fee elsewhere; then he ends at G - S - C (D4).
- When Agora paid a goodwill refund and the buyer later returns all goods without the shipping fee, the seller keeps the compensation. It is taken back only when the whole order is undone.

Settled by the owner on 2027-01-01 for M5:

- A seller who rejects a return chooses one of five reasons; there is no typed text.
- A buyer may ask again after a rejection or a partial refund, while something is left and the return window is open.
- The seller is not told of the cancel of an online order that was never paid.
- Buyer and seller are both told when staff close a cash claim without a payment.
- Notices for sellers leave the buyer app and show only in the inbox of the seller app.

Settled by the owner on 2027-01-01 for M8:

- Staff reject a payout with one of five reasons; there is no typed text.
- Money that the bank returns for a deleted account stays with Agora in a list of its own. It is neither paid out nor income until the owner decides.
- The seller is told of each order whose money is free, not once a day.
- Nobody decides about the own payout.
- The statement of an order is for its seller and for staff, not for the buyer.
- Finance pages avoid typing ("hạn chế nhập tất cả chạy kiểu nút bấm"). The system gives each approved payout its transfer code, staff copy it into the transfer and confirm with one button. So a wrong code cannot be typed, and a second transfer is no longer noticed by a different code.
- Corrections open from an item or a batch with amount and reason filled in. The amount can be changed, there is no note.
- What a seller in debt pays above his debt, or after sales already covered it, goes into his wallet. An erased seller has no wallet: there the rest goes back by bank. No transfer reference is typed; a booking is refused when the balance changed since the page showed it.

Settled by the owner on 2027-01-01 for M6:

- A return of goods for "Lý do khác" gives no shipping fee back. Staff can give it by a ruling or as goodwill.
- A claim without goods never includes the shipping fee, for no reason and also not by a ruling on it. Staff give the fee as goodwill.
- After a claim without goods a return of goods on the same order is blocked, also of other units, while that claim is pending, approved or decided. A rejected or closed one and a goodwill refund block nothing.
- The seller says once per return how many units can be sold again.
- When Agora gave the shipping fee as goodwill and the buyer later returns all goods out of a change of mind, the whole order is undone and the seller does not keep the compensation. In the other order he keeps it.
- "Units sold in 30 days" stay as they are until all goods of an order are back.
- A ruling for the buyer on a rejected return still gives what is left when he asked for money without goods in between. It waits while that claim is open and holds all the goods.

**As built (M7).** The changes `dispute-contract`, `dispute-holds-in-order`, `disputes-hold-first`, `cash-debts`, `notices-of-disputes`, `disputes-in-apps` and `disputes-removals`. Findings 4 and 5 of section 2 are done. Deviations from this plan beyond the blocks in sections 8 and 9:
- A ruling was already one transaction since M2. What was missing is the cash, the hold and the award.
- For an order paid online only an open hold reserves the value of a rejected claim, so a seller who rejects may give a goodwill refund at once. For cash orders the value stays reserved while it can be disputed.
- The metric of the age of disputes is in `order`.
- A ruling with nothing left closes the hold before the record goes to the dead-letter topic. When open claims or earlier holds have what is left, the hold stays open and the ruling waits.
- The limits of 7 days, 3 days, 24 hours and 5 days are constants.
- The admin app keeps its own copy of the steps of a dispute (OPEN, INVESTIGATING) until the service `cases` (N-43).

Settled by the owner on 2027-01-01 for M7:

- A dispute that Agora ended cannot be opened again for the same rejection or the same report of paid cash. Cash that the seller still owes can be disputed again 3 days after each rejected dispute.
- When the buyer confirms the cash during his dispute, the money of the seller is free at once. Staff only close the dispute.
- A ruling for everything gives all that the claim can get when it is applied, also when that is more than staff saw.
- A seller cannot give the value of a rejected cash return as goodwill while the buyer can still dispute it.
- A rejected return that could bring the buyer nothing, because vouchers paid the goods, cannot be disputed.
- A buyer can delete his account while a seller owes him cash by ruling. Staff settle the cash with the seller.
- The seller reads neither the text of the dispute nor the note of staff, on no page and through no API.
- The fee of a seller plan may be taken from money that is held for a ruling.
- The seller gets no notice when the buyer confirms cash that a ruling ordered. He sees it in the wallet.
- While the buyer's own claim for money without goods holds all the goods, he cannot dispute a rejected return. When that claim ends without a refund, he has 7 more days for the dispute, and the seller's money of the order is held until then.
- The same when the buyer loses a dispute that held all the goods (2027-01-02): his other rejected return gets 7 more days to be disputed.

D1, D3, D4 and D9 were shown to the owner in short form in the logistics session on 2026-12-31 ("theo bên họ hết"). Later that day the owner said to build. D2 and D3 touch people outside: legal should confirm D2, and D3 needs a line in the terms for sellers before a launch.

## 14. Left out

Real bank transfers and a real provider; commission on COD; ads as real money (N-42); evidence and conversation of a dispute (N-43); taking money back from a buyer; rules that staff edit (N-44); invoices and tax (PL-8).

## 15. Risks

- `order` becomes the largest unit of the money path; its rollback now also touches staff refunds.
- The state of money in `order` is a copy. If an answer is lost, the screen lags until the next repeat, at most 24 h.
- Xu can come back before the money is booked.
- A dispute holds the seller's money until staff decide. The age alert is part of M7, not an extra.
- M2 runs old and new events side by side; `analytics` and `notification` change reader in M3, in the release in which the old event stops, or numbers and messages double.
- A wallet hold for a COD ruling (D3) can hit money of orders that have nothing to do with it. That is its purpose, and it needs a line in the terms for sellers.
- Expected amounts in specs and tests change by some VND in M1, and by up to some hundred for partial refunds once commission follows goods.
- Some statements about screens come from an agent's reading and were not opened again.
