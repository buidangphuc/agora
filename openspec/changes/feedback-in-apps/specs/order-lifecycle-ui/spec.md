## MODIFIED Requirements

### Requirement: Lifecycle notifications open real pages

The notification shown to a seller for a new order SHALL be in the inbox of the seller app and open `/seller/orders/{id}` of the seller's own order there, and the pay reminder shown to a buyer SHALL open `/checkout/pay/{id}` on that buyer's own unpaid order. The notifications page of the buyer app SHALL ask for the notices of the audience BUYER only and SHALL render every `link_url` unchanged; the inbox of the seller app SHALL render only a path that starts with `/chat` as an absolute link to the buyer app.

#### Scenario: Order lifecycle: the new-order notification opens the seller order
- **WHEN** a buyer places an order and the seller opens "Thông báo" in the seller app and follows "Đơn hàng mới"
- **THEN** the seller lands on `/seller/orders/{id}` of the seller app showing that order with status 200
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `opens the order of a notice in the seller app`; `apps/seller/src/app/seller/orders/[id]/page.route.test.tsx` `renders the order named by the route id`; `apps/seller/src/app/notificationLinks.contract.test.ts` `the notification link %s opens the page %s`; `contexts/messaging/notification/internal/events/order_test.go` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order lifecycle: another seller cannot open the new-order link
- **WHEN** a different seller opens `/seller/orders/{id}` of an order that is not theirs, taken from the first seller's notification
- **THEN** the response is the not-found page (404) and shows no order data
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_GetOrder_Authz`

#### Scenario: Order lifecycle: the payment reminder opens the pay page
- **WHEN** the stack runs with the short reminder lead of the lifecycle overlay and a buyer's online order nears its deadline
- **THEN** the buyer's notifications page shows one payment reminder whose link opens `/checkout/pay/{id}` with the payment simulator visible
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestPaymentReminderNotifiesBuyer`

#### Scenario: A link that only looks like a seller path stays on the buyer app
- **WHEN** a notification's `link_url` is `/sellers/x`, `/checkout/pay/{id}` or empty
- **THEN** the item links to `/sellers/x`, `/checkout/pay/{id}` or `#` respectively, never to the seller app
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `renders the link of a notice unchanged`

## REMOVED Requirements

### Requirement: Returns follow the return window

**Reason**: It lets the page decide from status, window and refunds whether a return can be asked for.

**Migration**: `undo-screens` "A return is offered when the server allows it", with the texts about the window and the order that is not delivered; the rules themselves are in `undo-stages` "The allowed actions are the rules of the writes".
