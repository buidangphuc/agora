# Lane P: base

`O/` = `contexts/ordering/order/internal/`. Lines are those of the integration branch after M4 and L3b, before this lane. `CHANGED:` marks a difference from `plans/logistics/packages.md`.

## Goal

Everything that two or more lanes need, with no new behaviour of an order: contract, notice words, refusals, migration 0010, `delivered_at`, pure moves, topics, repair script. P is merged before any other lane starts. No code comments except in `.proto`.
Already built by L3b, do not redo: `GetDeliveryDetails` (contract, handler, gateway, gate, `repeatableReads`), `order.delivery_view`, `ORDER_NOT_HANDED_OVER`, `O/order/parcelcode.go`, `BuildHandedOverOutboxRow`. CHANGED: so P has no work in `edge/gateway`, `packages/go/pkg/auditx`, `audit.proto` or `audit-catalogue.json`.

## Files

Only P, also later:
- `contracts/platform/order/v1/{order.proto,undo_contract_test.go,lifecycle_compat_test.go}`, `contracts/platform/notification/v1/notification.proto`, `contracts/{texts_as_codes_contract_test.go,logistics_contract_test.go}`, `contracts/testdata/refusal-reasons.json`
- `packages/web/contract/src/views/`: `labels/{types,vi,en}.ts`, `labels.test.ts`, `notifications.ts`, `notifications.test.ts`, `enum-coverage.test.ts`
- `contexts/ordering/migrations/order/0010_parcel.{up,down}.sql`, `contexts/ordering/order/scripts/repair_release_window.sql` (new)
- `O/store/{order,saga}.go`, `O/store/{migration_test,parcel_repair_test}.go`, `O/rpc/{errors,errors_test}.go`, `O/order/handed_over.go`
- `infra/compose/topics.txt`, `infra/gitops/platform/infra/redpanda.yaml`, `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py`
- `contexts/messaging/notification/internal/store/notice_code_pg_test.go`

P first, then the named lane owns the file:
- H: `O/store/{handover,shipment}.go`, `O/store/fake/handover.go`, `O/order/{handover,shipment}.go`, `O/rpc/order.go`, `O/order/order.go`, `O/order/shipment_guard_test.go`, `O/rpc/reasons_test.go`
- F: `O/store/order_status.go`, `O/store/fake/order.go`, `O/order/receipt.go`, `O/rpc/receipt.go`
- W: `packages/web/contract/src/views/{orders.ts,orders.test.ts}`. The label sets and `notifications.ts` stay P's: W only reads them.
- S: `apps/seller/src/features/order/{refusals.ts,actions.test.ts}`; B: `apps/buyer/src/features/order/refusals.ts`; A: `apps/admin/src/features/orders/actions.ts`, `apps/admin/src/lib/gateway/orders.ts`, `apps/admin/src/features/admin/refusals.contract.test.ts`
- F and H: the test helpers of `order` that ship with one shared code (step 4)

Own entries only: `contracts/FEATURES.yaml`, `contexts/ordering/order/{FEATURES.yaml,README.md}`, `apps/buyer/FEATURES.yaml`, `openspec/changes/parcel-order-contract/**`.

## Steps

One commit per step, each green.

**1. Contract, with the words of the notices.** Generated code is git-ignored: run `make proto`, commit nothing generated.
1. `order.proto`: `UNDO_ACTOR_DELIVERY = 7;` after :577. CHANGED: also `RETURN_STATUS_CLOSED = 7;` after :547 (decision on open claims), comment "The order was cancelled because its parcel did not arrive; nothing is refunded by this claim. Not REJECTED: the buyer cannot dispute it." M4 kept both numbers free (`undo_answer_contract_test.go:36`).
2. Comments of `order.proto`, nothing else changes:
   - :230-233 `ConfirmReceipt`: add "FAILED_PRECONDITION with the reason ORDER_NOT_DELIVERED before delivered_at". Keep every existing word, `lifecycle_compat_test.go` reads them.
   - :247 `ForceFailSaga`: OWNER: open. May also cancel a SHIPPED order that is not delivered 14 days after its hand-over; an earlier one is refused with ORDER_STATUS_NOT_ALLOWED. Staff use it only when no parcel exists, or it is RETURNED or CANCELLED.
   - :745, :755 carrier: no real carrier name. `Shipment.carrier`: empty for orders handed over since parcels exist. `CreateShipmentRequest.carrier`: ignored.
   - :756 `tracking_code` and :1024 `tracking_number`: refused with TRACKING_CODE_NOT_ACCEPTED when set.
   - :894 `auto_complete_at`: "delivered_at + 7 days: ..." ("7 days" is asserted at `lifecycle_compat_test.go:886`).
   - :524-525, :912 and the comment above `shop_id` in `OrderShipped`: drop "Filled by/from logistics package L3".
   - `OrderCancelled` (:1095): `previous_status` can be SHIPPED, for a parcel that did not arrive.
   - `OrderShipped`: `carrier` is not filled any more; `goods_value` (:1181) = items_subtotal minus the shop's own discount, before platform voucher and xu.
3. `notification.proto`: import `platform/logistics/v1/logistics.proto` and `platform/order/v1/order.proto`. `NotificationParams`: `optional platform.logistics.v1.ParcelReason parcel_reason = 16;`, `optional platform.order.v1.CancelReason cancel_reason = 17;`. Comment of `carrier_name = 6`: "Not filled any more." Comment of code 4: "order_id, tracking_code." New codes after 21, before the comment about 100: All start with `NOTIFICATION_CODE_`; the comment of each names its params:
   - order_id, tracking_code: `PARCEL_OUT_FOR_DELIVERY_BUYER = 22`, `PARCEL_DELIVERED_BUYER = 23`, `PARCEL_RETURNING_BUYER = 25`, `PARCEL_RETURNING_SELLER = 26`
   - order_id, tracking_code, parcel_reason: `PARCEL_DELIVERY_FAILED_BUYER = 24`
   - order_id, cancel_reason; amount (money part, without xu), xu and currency only for what goes back to the buyer: `ORDER_ENDED_BY_DELIVERY_BUYER = 27`
   - order_id, cancel_reason: `ORDER_ENDED_BY_DELIVERY_SELLER = 28`
4. `notice_code_pg_test.go:27-39` in `notification`: set `ParcelReason` and `CancelReason`, count 17 instead of 15, `CarrierName` "Chuồn Chuồn". Otherwise it is red from this commit. Go tests of the contract: `undo_contract_test.go:84` add "DELIVERY", :120 add `7: "RETURN_STATUS_CLOSED"`; `lifecycle_compat_test.go:520` add `RETURN_STATUS_CLOSED=7`; two rows (16, 17, `EnumKind`, optional) in `texts_as_codes_contract_test.go:20`; new `TestParcelNoticesHaveFixedNumbers` in `logistics_contract_test.go` for codes 22 to 28.
5. Web, else `packages/web` does not compile (`labels/types.ts:75,111-112` is a Record over all codes):
   - `views/orders.ts:235` `getReturnStatusText`: `CLOSED` = "Đã đóng"; the same in `enum-coverage.test.ts:69` and in "names every return status" of `orders.test.ts`.
   - `labels/types.ts`: remove `ORDER_SHIPPED_BUYER` from `MoneyNoticeCode` (:64) and from `MONEY_NOTICES` (`labels.test.ts:100`). New sets, listed in `UnionSet` and `SETS` of the test as `chatNotice` is: `deliveryEndBuyer` and `deliveryEndSeller`: `Record<"PARCEL_RETURNED" | "PARCEL_LOST" | "PARCEL_DAMAGED" | "PICKUP_FAILED", string>`; `noticeMoney`: `Record<"MONEY" | "XU" | "MONEY_AND_XU", string>`. No label set may use an enum of `platform.logistics` (test "leave the parcel enums to views/parcels").
   - `ViewNoticeParams`: `trackingCode?`, `parcelReason?`, `cancelReason?` (strings; the last two are enum names, as `moderationReason`). `valuesOf`: `trackingCode`; `parcelReason` through `parcelReasonText` of `./parcels` (it takes the number: `ParcelReason[name as keyof typeof ParcelReason] ?? ParcelReason.UNSPECIFIED`, because the app sends "UNKNOWN" for a number it does not know); `cancelReason` through `deliveryEndBuyer` for code 27 and `deliveryEndSeller` for 28; `brand` = `SHIPPING_BRAND[language]`.
   - CHANGED: the brand is a placeholder `{brand}`, not text in the tables, because English labels may hold no Vietnamese letter. Add "brand" to `PLACEHOLDERS` in `labels.test.ts`.
   - `noticeText`, code 27: after the body append one space and the `noticeMoney` text: MONEY_AND_XU with both, MONEY with `amount`, XU with `xu`, nothing with none (absent or "0" is none). A missing amount must not turn the notice into the unknown text.
   - Words, Vietnamese (English with the same placeholders). Titles differ from each other:

   | Code | Title | Body |
   |---|---|---|
   | 4 | Đơn hàng đã được gửi | Đơn hàng của bạn đã được giao cho {brand}. Mã vận đơn: {trackingCode}. |
   | 22 | Đơn hàng đang được giao | Kiện {trackingCode} đang trên đường đến bạn. |
   | 23 | Đã giao hàng | Kiện {trackingCode} đã được giao. Hãy kiểm tra và xác nhận đã nhận hàng. |
   | 24 | Giao hàng không thành công | Kiện {trackingCode} chưa giao được: {parcelReason}. |
   | 25 | Kiện hàng đang quay về shop | Kiện {trackingCode} không giao được và đang được hoàn về shop. |
   | 26 | Kiện hàng đang hoàn về bạn | Kiện {trackingCode} không giao được và đang trên đường về shop của bạn. |
   | 27 | Đơn hàng đã bị hủy do không giao được | {cancelReason} |
   | 28 | Đơn hàng đã kết thúc do không giao được | {cancelReason} |

   `deliveryEndBuyer`: "Không giao được kiện hàng nên đơn đã bị hủy." / "Kiện hàng bị thất lạc nên đơn đã bị hủy." / "Kiện hàng bị hư hỏng nên đơn đã bị hủy." / "Không lấy được hàng từ shop nên đơn đã bị hủy."
   `deliveryEndSeller`: "Kiện hàng đã hoàn về shop. Tồn kho được cộng lại." / "Kiện hàng bị thất lạc. Tồn kho không được cộng lại." / "Kiện hàng bị hư hỏng. Tồn kho không được cộng lại." / "Không lấy được hàng. Tồn kho được cộng lại."
   `noticeMoney`: "Bạn được hoàn {amount}." / "Bạn được hoàn {xu}." / "Bạn được hoàn {amount} và {xu}."
   - Cases for code 4 and 22 to 28 in `CASES` of `notifications.test.ts`, 27 with amount, xu, both and none.

**2. Pure moves**, function bodies unchanged:

- To `O/store/handover.go`: `O/store/order_status.go:83-98` `ShipOrder`, `:234-255` `writeShipped`; `O/store/shipment.go:131-169` `insertShipmentTx`.
- To `O/store/fake/handover.go`: `O/store/fake/order.go:220-234` `ShipOrder`.
- To `O/order/handover.go`: `O/order/order.go:178-214` `UpdateOrderStatus`, `O/order/shipment.go:38-62` `shipOrder`. To `O/order/receipt.go`: `O/order/order.go:216-232` `ConfirmReceipt`.
- To `O/rpc/receipt.go`: `O/rpc/order.go:207-231` `ConfirmReceipt`.

**3. Refusals.** Contract test and table must change together with the code.
1. `O/order/handed_over.go`: `ErrTrackingCodeNotAccepted = errors.New("a tracking code is not accepted")`, `ErrShipFromUnknown = errors.New("the place the order is sent from is not known")`. `O/store/order.go:25`: `ErrOrderNotDelivered = errors.New("the order is not delivered yet")` (in `store`, because `checkReturnable` answers it).
2. `errorRules()` (`O/rpc/errors.go:64`), the first two targets from package `order`, the last from `store`:
   `refusal(..ErrTrackingCodeNotAccepted, codes.InvalidArgument, "", "TRACKING_CODE_NOT_ACCEPTED")`, `refusal(..ErrShipFromUnknown, codes.FailedPrecondition, "", "SHIP_FROM_UNKNOWN")`, `refusal(..ErrOrderNotDelivered, codes.FailedPrecondition, "", "ORDER_NOT_DELIVERED")`.
3. `TRACKING_CODE_TAKEN` goes. CHANGED: line 71 becomes `{Target: store.ErrDuplicateTrackingCode, Code: codes.AlreadyExists}`: code and message stay for the short time until H refuses typed codes, so `rpc/shipment_guard_test.go:51` and the spec of H stay true. In `reasons_test.go:215-226` drop the duplicate case and rename nothing.
4. `refusal-reasons.json` (sorted): delete line 53; add `ORDER_NOT_DELIVERED` FailedPrecondition `["buyer"]`, `SHIP_FROM_UNKNOWN` FailedPrecondition `["admin", "buyer", "seller"]` (the buyer meets it at checkout, step 8 of H), `TRACKING_CODE_NOT_ACCEPTED` InvalidArgument `["admin", "seller"]`. README of `order`, line 63.
5. Buyer `refusals.ts`: ORDER_NOT_DELIVERED "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng.", SHIP_FROM_UNKNOWN "Một sản phẩm trong giỏ hiện chưa thể giao. Vui lòng bỏ sản phẩm đó rồi thử lại." Seller `refusals.ts:8`: replace by TRACKING_CODE_NOT_ACCEPTED "Không cần nhập mã vận đơn: mã được tạo khi giao hàng. Hãy tải lại trang." and SHIP_FROM_UNKNOWN "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ Agora."; `actions.test.ts:71-75` takes the new reason with `Code.InvalidArgument`.
6. CHANGED: admin has no table of order refusals by reason. `lib/gateway/orders.ts`: two more values of `OrderErrorStatus`, `ship_from_unknown` and `tracking_code_not_accepted`; `failure` (:99) reads `errorReason(err, "order")` before the code. `actions.ts:29` `FAILED`: the same two texts, "Vui lòng liên hệ kỹ thuật." instead of the contact with Agora. `refusals.contract.test.ts`: `shownBy` entries `order/SHIP_FROM_UNKNOWN` and `order/TRACKING_CODE_NOT_ACCEPTED` that call `createShipmentAction`, and scope `order.edit` in the mocked principal (:34). These status names and texts are final; A only moves the two `shownBy` rows to `handOverOrderAction`.

**4. Migration `0010_parcel`, column, status.** Up:
```sql
ALTER TABLE orders ADD COLUMN delivered_at TIMESTAMPTZ;
UPDATE orders SET delivered_at = COALESCE(shipped_at, completed_at, updated_at) WHERE status IN (3, 4);
UPDATE orders SET tracking_number = '' WHERE tracking_number <> '';
CREATE UNIQUE INDEX orders_tracking_number_key ON orders (tracking_number) WHERE tracking_number <> '';
ALTER TABLE order_undos DROP CONSTRAINT order_undos_actor_check,
    ADD CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement', 'delivery'));
```
Down:
```sql
UPDATE order_undos SET actor = 'system' WHERE actor = 'delivery';
UPDATE order_reservations SET status = 4 WHERE status = 7;
UPDATE orders SET cancel_reason = 5 WHERE cancel_reason IN (9, 10, 11, 12);
UPDATE order_returns SET status = 3 WHERE status = 7;
ALTER TABLE order_undos DROP CONSTRAINT order_undos_actor_check,
    ADD CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement'));
DROP INDEX orders_tracking_number_key;
ALTER TABLE orders DROP COLUMN delivered_at;
```
- 7 becomes 4 (RELEASED), never 3 or 5: the sweep would put lost stock back. 5 is OTHER. CHANGED: `COALESCE`, because `shipped_at` can be NULL; status 7 of a return is undone too. Do not touch `updated_at`. Typed codes in `shipments` stay, and the down step cannot bring those of `orders` back.
- `O/store/order.go`: `DeliveredAt *time.Time` in `Order`; `delivered_at` last in `orderColumns` (:312-313) and `&o.DeliveredAt` last in `scanOrder` (:319). Not in the INSERT. Also here, because nobody edits this file after P: the field `closedClaimOutbox ReturnChangedOutboxBuilder` in `orderRepoConfig` and in `PostgresOrderRepository` (244-298), copied in `NewPostgresOrderRepository`, and `func WithClosedClaimOutbox(b ReturnChangedOutboxBuilder) OrderRepoOption` (the type is in `store/return.go:115`). F calls it in `closeClaims`, E wires it in `app.go`. `toWireOrder` (`O/rpc/order.go:307`): `DeliveredAt: ts(o.DeliveredAt)`. The fake keeps whole structs, nothing to do.
- `O/store/saga.go:48`: `ReservationStatusWrittenOff ReservationStatus = 7`.
- CHANGED, same commit: the new index is hit by the UPDATE before `shipments`, so `shipment_guard_test.go:187,276` would turn red. In `O/store/handover.go` add `trackingCodeTaken(err error) bool`: `pgconn.PgError` 23505 with `ConstraintName` exactly `orders_tracking_number_key` or `shipments_tracking_code_key`. `ShipOrder` answers `ErrDuplicateTrackingCode` for it around `updateStatusTx`, `insertShipmentTx` uses it instead of `strings.Contains`. H builds its retry on it.
- Same commit: the index makes helpers red that ship several orders of one database with one code. Make the code unique per order (`"TRK-"+id`): `O/events/{cod_share_test.go:40,dispute_test.go:126,payment_test.go:424}`, `O/store/{cod_sales_test.go:41,120,377,cancel_reason_test.go:67,cancel_outbox_test.go:127}`, `O/{order,rpc}/cancel_reason_test.go`, `O/order/cancel_outbox_test.go:102`, and every helper that passes `"T"`. Find them with `git grep -nE '"(TRK|T)"' -- contexts/ordering/order`.
- README of `order`: line 220 (migration) and the `orders` row of the table.

**5. Repair script** `contexts/ordering/order/scripts/repair_release_window.sql`, plain SQL without psql commands, one statement:
```sql
UPDATE orders SET delivered_at = COALESCE(shipped_at, completed_at, updated_at),
    auto_complete_at = CASE WHEN status = 3 AND auto_complete_at IS NULL THEN now() + interval '7 days' ELSE auto_complete_at END
WHERE status IN (3, 4) AND delivered_at IS NULL AND tracking_number !~ '^CC[0-9]{10}$';
```
README of `order`, section "Data": run it once after the old pods are gone, and again after a rollback was rolled forward: `kubectl -n agora-$ENV exec -i deploy/postgres -- psql -U postgres -d order_db < contexts/ordering/order/scripts/repair_release_window.sql`. Never the statement of the migration: it would mark parcels on the road as delivered. CHANGED: a double typed code on an old pod gives ALREADY_EXISTS without a reason (`packages/go/pkg/grpcx/status.go:120`), not Internal; accepted.

**6. Topics.** `logistics.events.notification.dlq` and `logistics.events.order.dlq` in `infra/compose/topics.txt` after line 35, and in the 7-day loop of `redpanda.yaml:139-154`; :32 add "CONSUME: allow groups order.logistics, notification.parcel."; :106 "consumed by order (+ .order.dlq), notification (+ .notification.dlq)".

## Red first

| Test | Red because |
|---|---|
| `TestUndoDecidedHasFixedNamesAndNumbers`, `TestTheUndoContractChangesNoEarlierNumber`, `TestLifecycleContract_EnumsHaveFixedNamesAndNumbers` | value 7 is missing |
| `TestTextsLeaveTheServicesAsFields`, `TestParcelNoticesHaveFixedNumbers` | fields 16, 17 and codes 22 to 28 are missing |
| `has its own text for every value of the contract`; `notifications.test.ts` cases of 4 and 22 to 28 | no text for CLOSED and the codes |
| `TestANoticeKeepsItsCodeAndEveryParameter` | the message has 17 fields, the test sets 15 |
| `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`, the refusal contract tests of the three apps | table first, then rules and texts |
| new `TestTheParcelMigrationMarksOldOrdersAndReverses` (`migration_test.go`; take `upTo` of `TestTheUndoMigrationFillsWhatWasPaidAndReverses` out as a helper) | up from 0009 on two shipped orders with one typed code: both delivered at their hand-over, codes empty, PENDING untouched; index and check present; then down with actor `delivery`, reservation 7, reasons 9 to 12, return 7: values 'system', 4, 5, 3; up again |
| new `TestAnOrderReadsWhenItWasDelivered` (`parcel_repair_test.go`) and a case of `delivered_at` in `rpc/order_test.go` | no column and no field |
| `TestCreateShipment_DuplicateTrackingCodeLeavesOrderUnshipped_Postgres` (existing) | red with the index alone, green with `trackingCodeTaken` |
| new `TestTheRepairLeavesAnOrderOnTheRoadUntouched` (`parcel_repair_test.go`, reads the script file, login of the service) | no script; a typed and an empty code of status 3 and 4 are repaired, an empty timer is filled and a set one kept, `CC1234567897`, PENDING, CANCELLED and an order already delivered stay; the second run changes 0 rows |
| `test_dlq_topics_have_seven_day_retention` with both topics | topics missing |

## OpenSpec

Change `parcel-order-contract`.
- MODIFIED `undo-contract` "One event carries every decided undo" (DELIVERY is 7, `RETURN_STATUS_CLOSED` is 7).
- MODIFIED `order-lifecycle-contract` "Order, OrderReturn and existing events gain lifecycle fields" (`auto_complete_at` = delivered_at + 7 days).
- MODIFIED `order-service-runtime` "Refusals a user can hit carry a stable reason" (list of reasons; the shipment scenario keeps only the cancelled order). H must not modify this one.
- ADDED `order-service-runtime` "Orders from before the parcels count as delivered at their hand-over" (migration, down, repair).
- ADDED `logistics-contract` "The notices of a parcel have a code and typed reasons".
- ADDED `typed-app-values` "The words of a parcel notice" (money sentence only with money or xu).
- MODIFIED `deploy-runtime` "Dead-letter topics keep records for seven days" (six topics).
- CHANGED: no delta for `undo-record`, `edge-route-policy` and `audit-query-contract`; L3b did the last two.

FEATURES: contract scenarios in `contracts/FEATURES.yaml`; migration, repair and refusals in `contexts/ordering/order/FEATURES.yaml` (entry at :12552 changes); words in `apps/buyer/FEATURES.yaml` beside :1459.

## Do not touch

- `contexts/logistics/**` and `units.yaml`: H. `payment` already reads the golden files of `order` in this way (`settlement/order_contract_test.go:30`, `units.yaml:525`); no other lane needs that folder.
- `contracts/event_types_contract_test.go`: E, for both entries of `ParcelMoved` (`contexts/ordering/order`, `contexts/messaging/notification`): the test needs both consumers in the code, and E is merged after N.
- `edge/**`, `packages/go/pkg/auditx/**`, `O/app/**`, `O/config/**`, `infra/observability/**`, `docs/**`, `e2e/**`, `tools/**`, migrations 0001 to 0009, the carrier entries of `contracts/fixed_sets_contract_test.go`.
- No rule on `delivered_at`, no refusal of a typed code, no new status write: H and F.

## Proof

```bash
make proto && make contract-lint contract-breaking     # contract-breaking compares with HEAD: run it before the commit
go test ./contracts/... ./packages/go/pkg/auditx/...
make check UNIT=contexts/ordering/order && make check UNIT=contexts/messaging/notification
python3 tools/asdlc/sql_check.py --base origin/main
for d in packages/web apps/buyer apps/seller apps/admin apps/shipping; do (cd $d && npm run check); done
e2e/.venv/bin/python -m pytest -q tools/asdlc/tests infra/gitops/tests
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
git grep -n TRACKING_CODE_TAKEN -- apps contexts contracts     # nothing
```
