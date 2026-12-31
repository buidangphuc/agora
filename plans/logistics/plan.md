# Logistics: a shipping app of its own

Status: APPROVED by the owner on 2026-12-31 ("bên kia duyệt rồi, bắt đầu làm đi"). Wave 1 starts with L1 and L2 on top of package C1 of `plans/typed-codes`; L3 waits for step M4 of the money design. Where this plan and the money design meet, **the money design wins** (owner, 2026-12-31: "theo bên họ hết nha"); sections 6 to 8 follow its draft (`plans/money-flows`, ADR-0029) and are compared again with the approved text. Nothing is built.
Written against `origin/main` at `8dfcc8dcd`. Takes over BACKLOG N-40. The split is argued in [ADR-0028](../../docs/adr/0028-logistics-service.md).
Drawings of the backend (architecture, states, flows, tables, events): [design.html](design.html). Every finding comes from reading code; none was reproduced. Each package starts with its red test.

## 1. What the owner asked for

- "Upgrade shipping/order, as if you opened a separate shipping app."
- "Do not care who operates it, focus on the app. It is one admin."
- "No name that is the same as a real brand."

So: one new web app, one kind of user (an admin of shipping), no courier app, no hub roles, no outside carrier, no carrier adapter.

**Goal.** An admin opens the app, sees every parcel, moves it from pickup to delivered or back to the shop, and the order, the buyer, the seller and the
money follow what really happened to the parcel.

**Failure would be** an app whose clicks change nothing in the order, or an order that still completes without a delivery.

## 2. Names

| Thing | Name |
|---|---|
| Brand shown to buyers, sellers and in the app | **Chuồn Chuồn** |
| Parcel code | `CC` + 10 digits, the last one a check digit |
| Web app | `apps/shipping`, port 3004 |
| Service | `logistics`, port 50069, database `logistics_db`, topic `logistics.events`, new context `logistics` |

A web search on 2026-12-31 found no delivery company called Chuồn Chuồn. That is not a trademark check. The name lives in one constant per language, so it is
cheap to change. The names of real carriers go: `SPX`, `GHN`, `GHTK`, `Viettel Post` in the footer of the buyer app, the admin form, the default of
`order`, proto comments, the seed, READMEs, specs, tests and e2e. A test refuses their return.

## 3. Today, in short

1. A parcel never moves: `AddShipmentCheckpoint` and `UpdateShipmentStatus` have no caller outside tests (`contexts/ordering/order/internal/order/shipment.go:77`).
2. An order completes 7 days after the seller's click, delivered or not (`internal/store/lifecycle.go:104-110`), and 15 days later the seller's money is free.
3. A refused cash-on-delivery (COD) parcel becomes a completed sale and earns the platform share. No row says who holds the cash.
4. An approved return of an online order is refunded without the goods coming back.
5. Nothing leaves SHIPPED except COMPLETED (`internal/order/transitions.go:63-71`).
6. The code is typed by hand, optional, and can never be corrected. The printed slip is a copy of the order page.

## 4. The app

Sign-in without registration, own cookies, `noindex`, own host, like `apps/admin`. The owner cares about the backend; the web part only has to work and uses the existing components. Whoever holds `shipment.view` gets in: the owner, or a staff account
in a group. The seed makes one account "admin vận chuyển" in one group with all permissions of this plan. No new role in `identity`.

| Screen | What the admin does there | Wave |
|---|---|---|
| Tổng quan | Counts per state, parcels late or stuck, delivered today; each number opens the filtered list | 1 |
| Kiện hàng | List with tabs per state; filter by province, shop, date; search by parcel code or order id; move many parcels at once, with a result per parcel | 1 |
| Chi tiết kiện | Sender, receiver, items, amount to collect, timeline; buttons only for the moves allowed now; a failed attempt asks for a reason | 1 |
| Sự cố | Failed attempts that wait for "giao lại" or "hoàn về", parcels without a move for 3 days, lost and damaged | 1 |
| Quét mã | Type or scan a code (a USB scanner types), pick a move once, scan many | 2 |
| In nhãn | Label A6 with barcode, sender, receiver, amount to collect; one or many | 2 |
| Tiền thu hộ | Cash collected and not yet handed over, per day; close a batch as received | 3 |
| Kiện trả hàng | Parcels from a buyer back to a shop | 3 |
| Bảng giá | Fee per zone and weight step, with a start date | 4 |

## 5. Parcel states

```
AWAITING_PICKUP ─▶ PICKED_UP ─▶ IN_TRANSIT ─▶ OUT_FOR_DELIVERY ─▶ DELIVERED
      │                                          ▲        │
      ▼                                          │        ▼
  CANCELLED                                 (try again) DELIVERY_FAILED ─▶ RETURNING ─▶ RETURNED
LOST, DAMAGED: from every state between PICKED_UP and RETURNING
```

- PICKED_UP may go straight to OUT_FOR_DELIVERY (same province).
- After the third failed attempt only RETURNING, LOST and DAMAGED are offered.
- Reasons: `NO_ANSWER`, `REFUSED`, `WRONG_ADDRESS`, `RESCHEDULED`, `PICKUP_FAILED`, `OTHER`. A note is free text and decides nothing.
- DELIVERED, RETURNED, CANCELLED, LOST and DAMAGED are final. The app asks before each; there is no undo.
- States, directions and reasons are enums of the proto. The database stores the text form of `packages/go/pkg/enumtext` (lower case, without the prefix) with a CHECK; events and RPCs carry the code and never a sentence;
  Vietnamese and English texts are values of one table per enum. One test compares proto, Go constants, CHECK and both text tables.
- Each move is one transaction: compare-and-set on state and version, one row in `parcel_events`, one outbox row. A repeated request with the same key changes nothing.
- Every move is audited first and fails closed, as AGENTS.md rule 6 asks of staff actions.

## 6. What the order does with it

`order` stays the only writer of an order. It consumes `logistics.events` once per parcel and version.

| Parcel | Order |
|---|---|
| created | Seller pressed "Giao cho Chuồn Chuồn": the order is SHIPPED as today and `order` makes the parcel code in the same transaction; a typed code is refused on every path. **No timer starts** |
| DELIVERED | `delivered_at` is set, `auto_complete_at` = delivered + the present setting (7 days). Status stays SHIPPED; screens show "Đã giao" from `delivered_at`. A COD parcel writes its row in `cod_cash` |
| RETURNED, CANCELLED | Order CANCELLED with a new reason, by a new actor `ActorDelivery`. The cancel writes an undo (`CANCEL`, actor `DELIVERY`) in the same transaction: all money that is left with shipping, xu and stock back, and the voucher too, however the order was paid (money D1) |
| LOST, DAMAGED | Same, borne by Agora, but its stock reservations become WRITTEN_OFF in the cancel transaction, and the sweep and the reconciliation skip them |

- **Receipt and return only after `delivered_at`.** Both are open from SHIPPED today. So an order can never be completed, or have an open return, when its parcel comes back.
- The actor of a cancel is passed, not derived from the reason; `CancelOrder` accepts from a buyer only the reasons of today. `payment` reads `UndoDecided` and not `OrderCancelled` (money step M3).
- A seller and staff lose the move SHIPPED to COMPLETED. It is left to the buyer ("Đã nhận được hàng") and to the timer after delivery.
- There is no 6th order status: 48 files name the present five.
- An order whose parcel nobody moves stays SHIPPED. That is on purpose; the parcel shows under Sự cố after 3 days. Such an order blocks the account deletion of buyer and seller, as an open order does today.
- The outage of `logistics` stops no browsing, checkout, payment, hand-over by the seller, or confirmation of a parcel already delivered. Events wait in Kafka.

## 7. Waves

**Order (money D9):** money steps M1 to M4, then wave 1 here, then money M5 to M8, then waves 2 to 4; wave 3 needs M3, M6 and M7.
Contract first in each wave. One draft PR per wave. OpenSpec changes instead of tickets.

### Wave 1: the app moves parcels and orders follow

| Package | Content | Proof |
|---|---|---|
| L1 contract | `platform/logistics/v1` (`ListParcels`, `GetParcel`, `MoveParcel`, `MoveParcels`, `GetParcelStats`, `GetTracking`), events, audit actions, permissions `shipment.view`, `shipment.edit`; in `order` the cancel reasons, `delivered_at`, and `GetDeliveryDetails`: name, phone and street of an order for a person with `shipment.view`, audited first; `OrderShipped` gets shop, provinces, payment method, amount to collect, goods value, promised day | contract tests |
| L2 service | `contexts/logistics/logistics` with skill `new-go-service`: tables `parcels`, `parcel_events`, `cod_cash`; consumer of `OrderShipped`, idempotent by order; the moves of section 5 | table test of every pair of states; two admins move one parcel at once and one wins; a redelivered event makes one parcel |
| L3 order | Section 6. `shipments`, `shipment_checkpoints`, `CreateShipment` and `GetShipmentTracking` go in a last PR of their own, after every caller moved, with a temporary exception in `buf.yaml`; the ship dialogs lose the code field; unique index on `orders.tracking_number`; seed, e2e helpers and the admin button stop completing orders as the seller | red first: a SHIPPED order past 7 days without delivery stays SHIPPED; a refused COD parcel ends CANCELLED and credits nothing |
| L4 app | `apps/shipping` from `packages/web/template` with the four screens of wave 1; session preset, compose, CORS, gitops, CI | component tests; e2e below |
| L5 buyer and seller | Timeline from `GetTracking`, notices for out for delivery, delivered, failed and coming back; notices for a cancel after returned, lost or damaged; true step names for COD ("Đã thanh toán" only when paid) | component tests |
| L6 names | Section 2, real carrier names out | the refusing test |

E2e: (a) admin delivers a parcel, buyer sees "Đã giao", the order completes after the timer; (b) three failed attempts of a COD parcel, returned, order cancelled,
stock back; (c) an account without `shipment.view` is refused.

### Wave 2: hand-over like a real one

- Shop gets street, contact name and phone for pickup, shown only to the owner of the shop and to `shipment.view`.
- Label, scan, bulk scan. The seller prints the same label; the present slip goes.
- The seller can ask to cancel before pickup with a reason. `order` sends the request as an event and `logistics` decides, so a parcel just picked up is never refunded. An order that is not handed over 3 days after `ship_by` is cancelled and refunded, COD too.
- The promised day = time to hand over + time on the road, counted from payment, and moves when the parcel is late.

### Wave 3: money and returns

- Cash of a COD parcel, recorded since wave 1: received by Agora when the admin closes the batch, then credited to the seller's wallet.
  The ledger is balanced and held per order, so a new kind of entry is held by itself; the accounts are `COD_CASH`, `SHIPPING`, `SHIPPING_SUBSIDY` and `COMPENSATION`. One reconciliation rule "collected = received = credited".
- An approved return makes a parcel from the buyer to the shop. `goods_back_at` is set when the shop has it, and the 72 h of `decide_at` count from there, online and COD alike. Not handed over in 7 days: the
  claim ends CLOSED. Every other accepted claim ends REFUND_DECIDED. The reason "chưa nhận được hàng" makes no parcel and is decided from the parcel's state.
- The shipping fee goes to Agora, and Agora pays the free shipping: both as ledger entries.
- LOST and DAMAGED: Agora pays the seller goods minus commission, as after a sale (money D4).
- A ruling on COD cash that the seller ignores: Agora pays the buyer by bank and takes it from the wallet (money D3).

### Wave 4: prices

- Weight and size on a variant, 500 g when missing; the order copies them.
- Table of fees by zone and weight step with a start date, permission `rate.edit`. `order` keeps a copy from events and computes alone, so checkout never calls
  `logistics`. The order stores the version it used.
- Two services at checkout, "Tiết kiệm" and "Nhanh"; a shipping voucher in `promotion`.

## 8. Money rules this plan sets

They hold when the owner approves the money design, which has the last word. The first five differ from today.

1. The seller no longer receives the shipping fee; Agora delivers and keeps it (wave 3).
2. Agora, not the seller, bears free shipping from 500,000 VND (wave 3).
3. Agora pays the seller goods minus commission for a parcel that it loses or damages (from wave 1 on, because step M4 of the money design books it from the start; agreed 2026-12-31).
4. An automatic refund waits for the goods (wave 3). The seller, staff and a dispute ruling can still refund at once.
5. A used voucher comes back when an order ends before delivery, however it was paid (wave 1).
6. COD stays without commission. A COD refund stays between seller and buyer, but a ruling for the buyer has an effect.

## 9. Left out

Courier app, hubs, routes, proof photos, outside carriers and their webhooks, insurance, several parcels per order, several orders in one parcel, tracking without sign-in.

## 10. Left to the builder

Column names, indexes, page layout within `packages/web/ui`, the exact Vietnamese texts, names of the RPC fields, the split of packages into lanes.
