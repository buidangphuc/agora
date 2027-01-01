# Lane T: seed and e2e of L3 and L5

Base: the integration branch; the lines are those after M4 and L3b. Merged last, after A. `T/` = `e2e/tests/e2e/`. `CHANGED:` = differs from `plans/logistics/packages.md`.

## Goal
After L3 an order completes only after its parcel was delivered, only the buyer or the timer completes it, and nobody types a code. Every scenario and the full seed must take that path: the seller ships, a staff member with `shipment.edit` moves the parcel, the order gets `deliveredAt`, then receipt, return, review or payout. Three new scenarios prove the flow.

## Files (only this lane edits them)
- `tools/seed/seed_full_marketplace.py`, `tools/seed/seed-marketplace.sh`, new `tools/seed/seed_shipping_staff.py`, new `tools/seed/tests/test_seed_orders.py`
- New: `T/support/parcel_support.py`, `e2e/unit/test_parcel_support.py`, `T/features/order/order_follows_parcel.feature`, `T/step_definitions/test_order_follows_parcel.py`
- `T/support/{oic_order,plp,prm_rma,review_order,d2,dde,order_work,xu}_support.py`, `T/flows/{__init__,order_flow}.py`
- `T/step_definitions/`: `cod_sales_count_steps`, `cod_platform_share_steps`, `fulfilment_integrity_steps`, `referral_reward_steps`, `payout_hold_steps`, `test_goodwill_refund`, `orders_ui_steps`, `d2_orders_steps`, `order_team_steps`, `seller_bulk_ship_steps`, `seller_cockpit_steps`, `test_notification_order_work` (`.py`)
- `T/features/`: `order/cod_sales_count`, `order/fulfilment_integrity`, `seller/payout_hold`, `payment/cod_platform_share`, `notification/order_work`, `frontend/seller_bulk_ship` (`.feature`)
- `e2e/src/pages/{seller_order_detail,seller_bulk_ship,seller_orders,admin_orders}_page.py`, `e2e/src/api/services/order_service.py`, `e2e/src/constants/gateway_endpoints.py`, `e2e/compose/README.md`
- `FEATURES.yaml` of `contexts/{payment/payment,analytics/analytics,growth/referral,identity/identity}`; in `contexts/ordering/order/FEATURES.yaml` only the entries of step 9 (shared file: next to related entries, never at the end)
- After F and N, only the proof of four scenarios (step 9): their `VERIFIED BY` lines in `openspec/changes/order-follows-parcel/specs/**` and `openspec/changes/parcel-notices/specs/**`, and their entries in `contexts/ordering/order/FEATURES.yaml` and `contexts/messaging/notification/FEATURES.yaml`

## Steps

**1. `T/support/parcel_support.py`.** Plain functions over `ue.call(path, body, token)` (`user_enforcement_support.py:55`), so that all three kinds of world can use them.
- `staff_token()`: one account per process, made with `staff_support.create_member_through_gateway(owner, ["shipment.view", "shipment.edit"])`; the owner token is a login of `get_test_data_manager().get_user_by_role("admin")`. Keep identifier and password and sign in again (`admin_eval_ui_support.login_result`) when the token is older than 30 minutes (`JWT_TTL_SECONDS` is 3600).
- `parcel_of(order_id)`: poll `/platform.logistics.v1.LogisticsService/ListParcels` with `{"search": order_id}` for up to 45 s; return the parcel with `direction` TO_BUYER.
- `move(steps)`, `steps` = list of `(parcel, to_state, reason)`: one `MoveParcels` per at most 50 moves (server limit, `rpc/handler.go:32`). Each move has `code`, `toState`, `expectedVersion` = the parcel's `version`, `requestKey` = a new uuid (required), `reason` when set. Fail unless every entry of `results` has `parcel`, and show the `refusal`. Return the new parcels.
- `deliver(*orders)`, `orders` = pairs `(order_id, token of the buyer or seller)`: move all parcels together, round by round; each takes the first of DELIVERED, OUT_FOR_DELIVERY, IN_TRANSIT, PICKED_UP that is in its `allowedMoves`. Never a fixed route: PICKED_UP goes straight out only inside one province (`parcel/moves.go`). Then poll `GetOrder` once per order until `deliveredAt` is set (45 s each).
- `receive(*orders)`: `deliver`, then `ConfirmReceipt` `{"id"}` with the buyer's token. When it is refused, the order must read COMPLETED (the 12 s timer was faster), else fail.
- `send_back(order_id)`: go out, then three times DELIVERY_FAILED with `PARCEL_REASON_NO_ANSWER` (out again after the first two), then RETURNING, RETURNED.

**2. Shared helpers.**

| Place | Today | Change |
|---|---|---|
| `T/support/oic_order_support.py:270-287` `put_in_status` | the seller sends COMPLETED | SHIPPED stays; for COMPLETED call `receive((order_id, buyer.token))`. Import `parcel_support` inside the function, as `login_admin` does (import cycle) |
| `T/support/prm_rma_support.py:39-54` | `request_return` ships a paid order | keep `ship_if_paid` as it is. In `request_return`, after it: read the order; when it is SHIPPED without `deliveredAt`, `deliver` it. This one line repairs every return scenario of table 4 |
| `T/support/plp_support.py:230` | `ship_and_complete(w, seller, order_id)` | `ship_and_complete(w, seller, buyer, order_id)`: the seller ships, then `receive`. Callers: `credit_and_release` (255, buyer `b`), `payout_hold_steps.py:46` (`plp.actors["b1"]`), `test_goodwill_refund.py:36` (`buyer`) |
| `T/support/review_order_support.py:70-75` | the seller ships and completes | the seller ships, then `receive`; the signature stays; correct the docstrings at 4 and 71 |
| `T/support/d2_support.py:164-169` | `complete=True` | remove the parameter, and the branch `kind == "completed"` in `d2_orders_steps.py:60-61`; no feature uses it |
| `T/flows/order_flow.py:58-97` | `create_shipment_via_api`, `complete_order_as_seller` | delete both, with their lines in `flows/__init__.py:14,16,39,41`. `orders_ui_steps.py:14,40-43`: "a delivered order" = ship as the seller, then `deliver`, no receipt |
| `T/support/xu_support.py:35-40,62-63` | friends buy one after another | split `first_purchase`: a part that places and ships; `earn` ships all orders and calls `receive` once for all (up to 4); `first_purchase` keeps its two outside callers |
| `T/support/dde_support.py:39-44` | docstring | the 12 s count from delivery |
| `e2e/src/api/services/order_service.py:24-26,56-68`, `gateway_endpoints.py:73-74` | `create_shipment` ("SPX Express"), `get_shipment_tracking` | CHANGED: delete them here and not in R1, they have no caller left; the docstring at 25 loses COMPLETED |

`order_lifecycle_support.py:44` `ship` does not change: `order/banned_seller_orders` and the notice scenario need an order that is only shipped.

**3. Scenarios with their own ship or receipt call.**

| Feature | Step code | Change |
|---|---|---|
| `order/cod_sales_count` | `cod_sales_count_steps.py:83-88`; `ConfirmReceipt` at 96 | the Given becomes `has a delivered COD order` and delivers after `ol.ship` |
| `order/fulfilment_integrity` | `fulfilment_integrity_steps.py:38-39` | new step between ship and receipt: `And the parcel of the order is delivered` |
| `referral/referral_reward` | `referral_reward_steps.py:49-50` | `ol.ship`, then `receive` |
| `payment/cod_platform_share` | through `put_in_status` | step text: `the shop "cash" ships the order and "bo" receives it` (`cod_platform_share_steps.py:29`); no other change |
| `seller/payout_hold` | `payout_hold_steps.py:38-47` | text: `the order of "L" is shipped, delivered and completed and its return window ends` |
| `order/goodwill_refund` | `test_goodwill_refund.py:36` | the new buyer argument only |
| `payment/cumulative_refunds` | `prm_pay_steps.py:58-61` | none: ships only, the order was paid online |
| `frontend/ui_orders_layout` | `d2_orders_steps.py:262` | none: ships only |

**4. Repaired by step 2 alone; run them, change nothing.**
- Need "delivered", through `request_return`: `order/{return_refund_settlement,dispute_refund,cash_refund,cod_refund_claims,direct_refund}`, `seller/return_refund_ui`, `frontend/dispute_cases_ui`, `admin/{customer_care_team,order_team}`, `engagement/dispute_escalation`, `analytics/net_order_facts` (partial return), `payment/xu_refunds`, `payment/cod_platform_share` (its return). `frontend/orders_ui` opens its return in the browser after `deliver`.
- Need a review of a completed order, through `completed_order_for`: `frontend/review_integrity_ui`, `seller/review_reply`, `admin/review_moderation` (2 scenarios), `frontend/search_rating_removed`, `identity/display_name`.
- Need released money, through `credit_and_release`: `admin/payout_queue` (2, destructive), `admin/finance_team` "Rejects a payout" (destructive).
- Need earned xu, through `xu.earn` or `xu.first_purchase`: `order/checkout_xu`, `frontend/checkout_xu_ui`, `payment/{xu_settlement,xu_refunds,cod_platform_share}`.
- Touch no hand-over: `payment/{undo_answers,plp_settlement_credit,plp_refund_deduction,psc_commission,provider_refund}`, `frontend/{order_lifecycle_ui,ui_orders_actions,ui_orders_detail,ui_orders_list}`, `order/admin_audit`.

**5. Texts that become false.**
- `notification/order_work.feature:14-21`: rename to `Order work: A shipped order reaches the buyer feed once with its parcel code`; steps `"sa" ships the order`, then `"b1" has exactly one shipped notice with the parcel code of the order`. In `test_notification_order_work.py:44-68` and `order_work_support.py`, find it by `code` = `NOTIFICATION_CODE_ORDER_SHIPPED_BUYER` and `params.orderId`, because lane N stores no title; `params.trackingCode` equals `trackingNumber` of `GetOrder` and matches `^CC[0-9]{10}$`. Keep the 6 s hold of `settle`.
- `frontend/seller_bulk_ship.feature:11,14`: `the seller confirms the bulk hand-over`; `the first bulk-ship order shows its parcel code on its detail page`. The scenario name stays. In `seller_bulk_ship_steps.py:81-117` read the code with `GetOrder` as the seller. Line 107 looks for the old refusal text and could no longer fail: replace it by "all 3 orders read SHIPPED". Delete `CANCELLED_REASON` and `tracking_inputs` in the page object.
- `seller/seller_cockpit.feature` (text stays): `seller_order_detail_page.py:30` button `Giao cho Chuồn Chuồn`; the toast (46) is found by `CC[0-9]{10}` inside the toast and not on the whole page; the confirm button (42) as lane S reports it.
- `admin_orders_page.py:11` `SHIP`: "Bàn giao vận chuyển" (stays), one click, no field. `seller_orders_page.py:44-46` `fulfill_button` has no caller: delete.
- `order_team_steps.py:101`: the action becomes `order.admin_status_update`, because lane A hands over through `UpdateOrderStatus` (`O/rpc/order.go:191`). The feature text stays.

**6. New `order/order_follows_parcel.feature`** (tag `@order`; steps from `oic_order_steps`; the titles are those of F's change, letter by letter):
1. `Order follows parcel: A delivered order shows its delivery and completes by the timer`: seller, listing, buyer, `"b1" has a Shipped order for 1 of "L"`; When staff deliver the parcel; Then the order page of `b1` shows "Đã giao" inside `data-testid="order-timeline"`, and the order read by `b1` is Completed without a receipt call. Look in the timeline and not at the badge: the badge changes after 12 s.
2. `Order follows parcel: Three failed attempts end a cash order and bring the stock back`: stock 10, a Shipped order for 2; When `send_back`; Then Cancelled, `cancelReason` = `CANCEL_REASON_PARCEL_RETURNED`, and `the stock of "L" is back to 10`.
3. `Order follows parcel: A seller cannot complete an order`: a Shipped order; When `"sa" calls UpdateOrderStatus to Completed on the order`; Then `the call fails with "permission_denied"` and the order is Shipped.

**7. Windows.** `AUTO_COMPLETE_AFTER=12s` and `RETURN_WINDOW=20s` stay (`e2e/compose/standing.yaml:62-63` and both `envs/*/services/order.yaml`).
- The 12 s start at delivery; then the 20 s start. So a return or a dispute has 32 s after `deliver`: deliver directly before it, never earlier in the scenario.
- An open return stops the timer only while it is PENDING, or APPROVED on an order paid online (`O/store/lifecycle.go:95-99`). Plan COD scenarios for an order that may be COMPLETED.
- No scenario clicks "Đã nhận được hàng". One that does later must load the page after the delivery.
- `e2e/compose/README.md:17`: "a return opened right after shipping" becomes "right after delivery".

**8. Seed.**
1. Move the Python block of `seed-marketplace.sh:72-137` unchanged into `tools/seed/seed_shipping_staff.py` (same environment variables); the shell function calls it by the folder of the script. CHANGED: the design left open who makes the account. `seed_full_marketplace.py` runs the same file with `subprocess` and `sys.executable`, then signs in with `SHIPPING_EMAIL` / `SHIPPING_PASSWORD` (defaults of `seed-marketplace.sh:36-37`). A failure ends the seed, as in `open_shop` (1226). Not in a dry run.
2. One method `complete_orders(orders)`, `orders` = `(order_id, seller token, buyer token)`: ship each without a code (status 3); wait for the parcels; move them in groups of at most 50 by `allowedMoves`; wait for `deliveredAt`; `ConfirmReceipt` as the buyer, where COMPLETED counts as done. Every answer that is not 200, every `refusal` and every timeout ends the seed with the order id and the answer. In a dry run it returns at once.
3. `_complete_order_for_review` (1476-1504) only places the order; `seed_order_history_and_reviews` (1506) collects the 15 orders, calls `complete_orders` once, then writes the reviews and checks those answers. The history loop (1580-1592) collects too and calls it once at the end.
4. CHANGED: `payment_method` 2 is `MOCK_MOMO` and is never paid here, so its hand-over was always refused without a word. Only COD orders go to `complete_orders`. The rows of `created_orders` (1594-1604) take the status that the order really has (in a dry run COMPLETED, as today), and the last lines print completed and unpaid orders as two numbers.
5. The `SPX-VN-` codes (1501, 1586) go.

**9. `FEATURES.yaml`.**
- CHANGED: the design adds `logistics` to the `services` of every scenario that needs a delivery. `e2e/docs/FEATURE_MANIFEST.md:38-40` leaves out a unit that only prepares a Given. So add it only where a When or Then step needs the delivery, once per scenario:
  - `order`: `order.ofi-the-buyer-confirming-a-cod-order-commits-its-vou`, `order.direct-refund-the-refund-reaches-the-seller-the-buyer-and-the-figures`
  - `payment`: `payment.payout-hold-from-sale-to-payout`, `payment.cod-platform-share.cps-16-…`, `payment.xu-refunds.xur-16-…`
  - `analytics`: `analytics.net-facts-partial-return-keeps-the-units`
  - `referral`: `referral.a-return-before-release-voids-the-reward-and-the-next-order-qualifies`
  - `identity`: `auth.display-name-a-buyer-sets-a-name-that-others-see`
- F and N wrote their entries as `not-testable` with a Go test. Now that the feature files exist, change exactly these four: `status: automated`, `covered_by`, and `VERIFIED BY` in the spec delta names the feature file and title (the Go test may stay beside it). In `notification`: "Order work: A shipped order reaches the buyer feed once with its parcel code". In `order` the three scenarios of step 6, with `services`: 1 `[order, logistics, buyer]`, 2 `[order, logistics, listing]`, 3 `[order]` (CHANGED: no parcel is moved in it).

## Red first
- `e2e/unit/test_parcel_support.py`, `ue.call` replaced by a small fake (red: no module):
  - `test_a_parcel_follows_the_allowed_moves`: one route with IN_TRANSIT, one without
  - `test_several_orders_move_in_one_call`
  - `test_a_refused_move_fails_with_its_reason`
  - `test_a_receipt_after_the_timer_counts_as_done`, and a refused receipt of a SHIPPED order fails
  - `test_a_return_delivers_a_shipped_order_first`: `request_return` calls `deliver` before `CreateReturnRequest`, and not for a COMPLETED order
- `tools/seed/tests/test_seed_orders.py`, a `Platform` as in `test_seed_shops.py:17`:
  - `test_the_full_seed_completes_orders_through_the_parcel` (red: the seller sends status 4, no `MoveParcels`)
  - `test_the_full_seed_sends_no_tracking_code` (red: `SPX-VN-`)
  - `test_the_full_seed_stops_when_an_order_is_refused` (red: answers are ignored)
  - `test_the_full_seed_leaves_an_unpaid_online_order_alone` (red: it is shipped and exported as completed)
- The three scenarios of step 6: red on an environment without L3 (no parcel; the seller may complete).

## OpenSpec
T writes no requirement and no scenario; it changes only the four `VERIFIED BY` lines of step 9. The scenarios of step 6 are in F's change `order-follows-parcel`: 1 under "A shipped order completes by itself after the auto-complete window" (`order-receipt-completion`), 2 under "A delivery that fails ends the order" and 3 under "Order status changes follow one transition table with actor classes" (both `order-lifecycle-guards`). The notice scenario is in `parcel-notices` (N), the bulk ship steps in `parcel-in-the-apps` (S).

## Do not touch
`contexts/**` except the entries of step 9, `apps/**`, `packages/**`, `contracts/**`, `infra/**`, `openspec/**` except the four lines of step 9, `docs/**`, `e2e/compose/standing.yaml`; `frontend/checkout_coherence_ui.feature` and its steps (money session). No timer value, no new `skip`, no fixed `sleep`, no SQL. No comments in the diff beyond docstrings as in the files around it. The other FEATURES entries of `notification`, and those of `apps/seller` and `apps/admin`, belong to N, S and A.

## Proof
1. `cd e2e && .venv/bin/python -m pytest unit scripts/tests -q` and `.venv/bin/python -m pytest --collect-only -q`
2. `e2e/.venv/bin/python -m pytest tools/seed/tests -q`; `python3 tools/seed/seed_full_marketplace.py --dry-run --export-json <scratch file>`
3. `e2e/.venv/bin/python e2e/scripts/features.py --strict`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
4. `git grep -nE "SPX|create_shipment|complete_order_as_seller|ORDER_STATUS_COMPLETED\"\)" -- e2e/src e2e/tests tools/seed` finds nothing.
5. After all lanes are merged, the integrator runs step 6 and every feature of tables 3, 4 and 5 on a feature environment with `logistics`, then the full seed twice.
