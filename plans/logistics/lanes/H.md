# Lane H: the hand-over makes the parcel code

`O/` = `contexts/ordering/order/internal/`. Lines are those of the integration branch before lane P's pure moves; after P find moved functions by name.
Start: after P is merged. Write in parallel with F, but merge AFTER F and rebase on it (see step 9). Merge order: P, W, F, H.

## Goal

Every way of shipping ends in `shipOrder`. There, and nowhere else, `order` makes the code (`CC` + 9 random digits + Luhn digit), stores it on the order and on the shipment, and sends the full `OrderShipped` in one transaction. Nobody types a code.

Built already, only call it: `NewParcelCode(io.Reader)` (`O/order/parcelcode.go:12`), `BuildHandedOverOutboxRow(o, code)` (`O/events/order_shipped.go:46`) with the field table in `O/events/handed_over_test.go`.

## Files

- `O/order/{handover,shipment,order,checkout}.go`, `O/rpc/{order,shipment}.go`, `O/store/{handover,shipment}.go`, `O/store/fake/{handover,shipment}.go`, `O/events/order_shipped.go`, `O/upstream/domain.go`
- New: `O/events/testdata/order_shipped*.golden.json`, `O/events/order_shipped_contract_test.go`, `contexts/logistics/logistics/internal/events/order_contract_test.go`
- `units.yaml`: the logistics unit names the golden files of `order` as an input, as the payment unit does (525)
- `contexts/logistics/logistics/README.md` (line 22 only) and `FEATURES.yaml` (one entry)
- Tests: `O/order/{shipment_guard,ship_from,order,banned_seller,checkout_sequence,cancel_reason,confirm_receipt,fulfilment_voucher,transitions}_test.go`, `O/order/handover_test.go` (new), `O/{order,rpc,store}/eventfix_test.go` (the copy of the builder at 346), `O/rpc/{shipment_guard,shipment_status,order_admin_audit,order,server,reasons}_test.go`, `O/events/{handed_over,envelope,relayer,type_contract}_test.go`, `O/store/{shipment,status_cas,status_effects}_test.go`, `O/upstream/principal_test.go`; fixtures of the checkout tests that step 8 turns red. In `cancel_reason`, `confirm_receipt`, `fulfilment_voucher`, `transitions`, `type_contract`, `order`, `server` and `reasons` change only the calls and the typed codes. Where F touched the same test file, edit only the functions about shipping.
- Test files of `O/app` (E's; `auto_complete_window_test.go` is F's): only the small edits that the new signatures and the refusal of a typed code force. `auto_complete_window_test.go:24` sends `TRK-1` and must send none.
- `contexts/ordering/order/{FEATURES.yaml,README.md}`: only the entries and rows named below. Test references in `apps/seller/FEATURES.yaml:488` and `contexts/messaging/notification/FEATURES.yaml:261,462` are avoided by keeping test names, except 488 (see "Needs").

## Steps

1. **Builder.** In `events/order_shipped.go` delete the old `BuildShippedOutboxRow(store.Shipment)` (31-44) and rename `BuildHandedOverOutboxRow` to `BuildShippedOutboxRow`. The event id is seeded from the order id; correct the parameter name and comment at 23-26.
   CHANGED: the name of the old builder is kept with a new signature, so `app/app.go:174`, `app/wiring_test.go:49` and `app/broker_test.go:205` (lane E) compile untouched.
2. **Builder type** (`store/shipment.go:62`): `type ShipmentOutboxBuilder func(o Order, parcelCode string) (outbox.Row, error)`. `store/order.go` names only the type and is not edited.
3. **Origin of the event.** Add to `store.Shipment`, beside `BuyerID`/`SellerID` (not persisted): `ShopID string`, `ShipFromProvince int32`. The signature of `ShipOrder` and of `OrderShipper` stays.
4. **`writeShipped`** (`store/order_status.go:234`, after P in `store/handover.go`):
   - with a shipment: `insertShipmentTx`, then copy the row, and only where the row is empty take `ShopID`/`ShipFromProvince` of the shipment for the event; the order row in the database is not changed;
   - build with `r.shippedOutbox(eventOrder, o.TrackingNumber)`; no extra read;
   - `ship == nil` (`UpdateOrderStatusFrom` to SHIPPED) has only test callers: keep it working with the same builder.
5. **Collision.** The store side is P's: `trackingCodeTaken` in `store/handover.go` knows both constraints by exact name and `ShipOrder` answers `ErrDuplicateTrackingCode`. Do not build it again; the sentinel and its row without a reason stay.
   In the service: `shipOrder` makes a code, calls `ShipOrder`, and on `ErrDuplicateTrackingCode` repeats the whole transaction with a new code, at most 5 calls in total, then `fmt.Errorf("no free parcel code after 5 tries")`, which answers Internal: do not wrap the sentinel. `ErrStatusConflict` and any other error are never repeated.
   Test seam: field `parcelCode func() (string, error)` in `OrderService` (`order/order.go:43`), default `NewParcelCode(rand.Reader)` in `NewOrderService`, option `WithParcelCodes(func() (string, error))` in `order/handover.go`.
6. **`shipOrder(ctx, orderID, from)`** (`order/shipment.go:38`, after P in `order/handover.go`):
   1. `GetOrder`. If its status is not in `from`, go straight to `ShipOrder`, so that the refusal stays ORDER_STATUS_NOT_ALLOWED.
   2. `ShippingAddress.Province == 0`: `ErrShipFromUnknown`, without a listing call.
   3. `ShopID == ""` or `ShipFromProvince == 0`: read the listing of `Items[0]` once, before the transaction. Always as the service: new `func AsListingReader(ctx context.Context) context.Context` in `upstream/domain.go`, returning `sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, listingReadScope)`. This beats a user in the context (`packages/go/pkg/upstream/upstream_test.go`, `TestPerCallServicePrincipal`), and `serviceStockClient.GetListing` (137) passes it on. Do not change `GetListing` itself.
      Fill only the missing value. NOT_FOUND, a nil listing, no items, or a value still missing: `ErrShipFromUnknown`. Any other error of listing is returned wrapped (`%w`): `grpcx.Status` keeps UNAVAILABLE and DEADLINE_EXCEEDED of an upstream, so no new rule is needed.
   4. `ShipOrder` with `Shipment{OrderID, TrackingCode: code, Status: Pending, ShopID, ShipFromProvince}`: carrier `''`, **no checkpoint, no sentence**.
   5. Log `order_id`, `shipment_id`, `tracking_code`; drop `carrier`; nothing about the address or the listing.
   On `ErrShipFromUnknown` log a warning with the order id and count `marketplace_order_ship_from_unknown_total` (otel meter `order/handover`, counter `order.ship_from_unknown`, pattern: `refused` in `contexts/logistics/logistics/internal/events/consumers.go`; check the exported name against the prefix that the other metrics get).
7. **Handlers.**
   - `rpc/order.go:189` and `rpc/shipment.go:41`: after the access check and before the audit call: `strings.TrimSpace(code) != ""` returns `h.fail(ctx, order.ErrTrackingCodeNotAccepted)`, on `UpdateOrderStatus` for EVERY target status.
   - `rpc/shipment.go:42-52`: delete the carrier code and the `SPX`; the audit event has no `Metadata`. The carrier of a request is ignored, never refused.
   - Delete `defaultCarrier` (`order/shipment.go:15`). The service becomes `CreateShipment(ctx, orderID)` and `UpdateOrderStatus(ctx, id, actor, to)`.
8. **Checkout refuses a cart that could not be shipped** (own commit). In `CreateOrdersFromCart`, directly after `selectForCheckout` (`order/checkout.go:65-68`), whose `precheckPrices` fills `ShopID` and `ShipFromProvince` from listing (`flashprice.go:161-167`): when any item lacks one of them, `return abandon(ErrShipFromUnknown)`. Without a key no saga exists yet; with a key its saga was made at the start, and `abandon` marks it failed, which frees the key. Nothing is held. Not inside `selectForCheckout`: `PreviewCheckout` calls it too (`order/preview.go:44`), and it and the fee for an unknown province must stay. P gave the reason a buyer text. Test listings get a shop and a province in the shared fake, not in each test.
9. **After F is merged:** `UpdateOrderStatus` (`order/order.go:186-214`) keeps one path. A target other than SHIPPED, or actor buyer or system, is `ErrActorForbidden`; delete the `else` branch, `COMPLETED_BY_SELLER` and `settleVoucherInline` there.
10. **In-memory store** (`fake/order.go:220-234`, after P `fake/handover.go`): keep `hasTrackingCodeLocked`; `insertLocked` without checkpoints needs no change.
11. **README of `order`:** rows 31, 45, 50, 63 (reasons), 199, 216, 229: no typed code, no default carrier, event id per order, all parcel fields filled. README of logistics line 22: "because `order` does not fill them yet" becomes "an event of an older version".

## Red first

| Test | Red because |
|---|---|
| `TestEveryHandOverMakesOneCode` (order, Postgres): `CreateShipment` and `UpdateOrderStatus`; order, `shipments` and event hold the same `^CC[0-9]{10}$` with a right check digit | today the code is empty |
| `TestAHandOverHasNoCarrierAndNoCheckpoint` | default carrier and one checkpoint |
| `TestATypedCodeIsRefused` (rpc): both calls; seller and staff; targets SHIPPED and COMPLETED; `"  "` is accepted; a carrier alone is accepted; no audit call, order unchanged; a stranger still gets PERMISSION_DENIED | the code is stored |
| `TestATakenCodeIsMadeAgain` (Postgres), once per constraint: injected codes A, A, B; one order row, one shipment, one outbox row. `TestFiveTakenCodesGiveUp`: 5 calls, order still PAID, Internal | no retry |
| `TestALostClaimIsNotRepeated`: `ErrStatusConflict` gives one call | guards the loop |
| `TestTheOriginIsReadOnceFromListing`: staff ships an order without shop or province whose listing is hidden; the call carries `service-order` with `listing.read`; the event has the values, the row does not | nothing is read |
| `TestAnUnknownOriginIsRefused`: NOT_FOUND, no province in the listing, no province of the buyer: `SHIP_FROM_UNKNOWN`, no write. `TestAListingOutageIsNotAnUnknownOrigin`: UNAVAILABLE. `TestACancelledOrderKeepsItsRefusal`: ORDER_STATUS_NOT_ALLOWED | no such check |
| `TestCheckoutRefusesACartWithoutAnOrigin`: no reservation, no voucher; without a key no saga; with a key the same key works again once the listing has its province | it is placed |
| `TestAPreviewWithoutAnOriginStillAnswers`: `PreviewCheckout` of the same cart gives its quote | guards the place of the check |
| `TestTheHandOverMatchesTheGoldenFile` (order) writes `order_shipped_cod` and `order_shipped_paid`; `TestOrderShippedOfOrderMakesAParcel` (logistics) feeds them to the real `OrderConsumer.Handle` with a fake `ParcelCreator` and checks every field | no golden file. Pattern: `testkit.MatchGoldenEvent` in `O/events/payment_contract_test.go:57`, `testkit.GoldenEvent` in `contexts/payment/payment/internal/settlement/order_contract_test.go:30`; path only, no import across contexts |

COD, prepaid, total 0 and both vouchers are covered by the table in `handed_over_test.go`: keep it.

Rewrite, keep the names: `TestCreateShipment_{PaidOrderShips,CODPendingOrderShips,CancelledOrderIsRefused,PendingOnlineOrderRefused,OutboxSameTransaction_Postgres}`, `TestUpdateOrderStatusShipsCODFromPending`, `TestCreateShipmentAfterUpdateOrderStatusShippedRefused`, `TestCreateShipmentAdminWritesAuditEvent`.
Delete: `TestCreateShipmentWithoutACarrierUsesTheDefault`, `TestShippingWithoutATrackingCodeNeverInventsOne`, `TestCreateShipment_DuplicateTrackingCodeLeavesOrderUnshipped_Postgres`, `TestUpdateOrderStatusShippedStoresTheGivenTrackingCode`, `TestCreateShipmentDuplicateTrackingCodeIsAlreadyExists`, `TestCreateShipmentAdminEmptyCarrierRecordsSPX`, `TestCreateShipmentAuditCarrierTruncated`.

## OpenSpec

Change `parcel-hand-over`. A MODIFIED block must keep every scenario title; where a title became false (default carrier, no code, truncated carrier) use REMOVED for the requirement and ADDED under a new title.

| Capability | Requirement | Change |
|---|---|---|
| `order-lifecycle-guards` | "Shipment creation moves the order through the table" (233) | code made by `order`, typed code refused, retry on collision, no carrier, no checkpoint (F takes the same sentences out of the table requirement) |
| `order-lifecycle-guards` | "Status changes are compare-and-set" (116) | the duplicate-code scenario keeps its title and is proved by `TestFiveTakenCodesGiveUp`; no checkpoint in the transaction |
| `order-admin-audit` | "Admin shipment creation is audited" (120), "Admin order actions are visible in the audit log end to end" (159, scenario 178) | no `carrier`; drop the truncation scenario |
| `order-service-runtime` | "Upstream calls carry the least-privilege principal chosen per call" (202) | the hand-over reads the listing as the service, also in the request of a user |
| `shipping-origin` | ADD "A hand-over always knows shop and province" | steps 6 and 8 |
| `logistics-parcels` | "A parcel comes from a shipped order" (61) | ADD the contract scenario |

FEATURES: unit `contexts/ordering/order`, entries `order.*` next to the hand-over ones; change 148 (`order.shipment-tracking`), 1479, 2573, 2777, 11040, 12392, 12406; delete the entry of the truncated carrier (title at 2622) and trailer `Counts-Fall:` in that commit. One entry in `contexts/logistics/logistics/FEATURES.yaml`.

## Do not touch

`O/store/{order,order_status,saga,undo,return}.go`, `O/rpc/errors.go`, `O/app/**` (except the small test edits above), `O/config/**`, migrations, `contracts/**`, `edge/**`, `apps/**`, `e2e/**`, `infra/**`, `docs/**`, every other file of logistics. No removal of `CreateShipment`, `GetShipmentTracking` or the shipment tables: that is R1 and R2. `AddShipmentCheckpoint` stays.

From P: `ErrTrackingCodeNotAccepted`, `ErrShipFromUnknown` with the audience admin, buyer and seller and their texts, `trackingCodeTaken`, the index. `O/order/order.go` is this lane's after P: the field of step 5 and the dead branch of step 9. Needs from S: the test name in `apps/seller/FEATURES.yaml:488` becomes `TestEveryHandOverMakesOneCode`.

## Proof

```
go test ./contexts/ordering/order/... ./contexts/logistics/logistics/internal/events/...
make check UNIT=contexts/ordering/order
make check UNIT=contexts/logistics/logistics
git grep -nE "SPX|defaultCarrier|đơn vị vận chuyển" -- contexts/ordering/order/internal ':!*_test.go'     # no carrier, no sentence of a shipment
openspec validate parcel-hand-over --strict
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
```
Quote each red line before its green one. A skipped store test is a failure.
