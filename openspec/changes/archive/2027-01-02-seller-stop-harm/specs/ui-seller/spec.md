## MODIFIED Requirements

### Requirement: The seller order detail is an Advanced Profile on real data

`/seller/orders/[id]` SHALL be a server component using real order data (`getOrder`), not hard-coded content.
It SHALL show `Breadcrumb`, a header `Descriptions` (order id, created at, payment method, tracking number), a
status `Statistic` with `Tag` (a shipped order with a delivery time reads "Đã giao"), a fulfilment `Stepper` of
five steps with `aria-current="step"` on the last reached one, `Tabs` for items (`Table`, line totals with
`PriceTag`) and shipment, and `Descriptions` for recipient, address and phone. The steps SHALL be Chờ xử lý, Đã
thanh toán, Đang giao hàng, Đã giao, Đã hoàn thành for an order paid online or with nothing to pay, and Chờ xử lý,
Đang giao hàng, Đã giao, Đã thanh toán, Đã hoàn thành for a cash order or one without a payment method. The
shipment tab SHALL read `LogisticsService.GetTracking` by order id, only when the tab is open and the order has a
tracking number, and SHALL show the parcel to the buyer with "Chuồn Chuồn", its code, its state and its steps.
A missing parcel of a shipped order that is not delivered SHALL read "Đang chờ tạo kiện", a missing parcel of any
other order "Chưa có thông tin vận chuyển", and a failed read "Chưa tải được hành trình". A cancelled order SHALL
be explained by the seller words of its cancel reason. "In phiếu" SHALL print only the packing slip: every element that is not the slip SHALL be
hidden in print, on the order page and on the print page, and so SHALL the returns tab inside it. The slip SHALL
hold no commission, net amount or wallet entry. "Giao cho Chuồn Chuồn", on the order page and in a row of the
order list, SHALL open a confirm `Modal` that names the order and has no field, and only its confirmation SHALL
call `shipOrderAction` (pending, disabled, toast with the tracking code, `revalidatePath`). A failure SHALL stay
in the dialog as an `Alert` without a toast, and a call without an answer is a failure with "Chưa nhận được kết
quả. Vui lòng thử lại.". The button SHALL be shown only for a paid order or a cash order that waits. An unknown
order or one not belonging to the seller SHALL show `not-found.tsx`.

#### Scenario: Detail shows the real order

- **WHEN** a seller opens `/seller/orders/<id>` for one of their orders
- **THEN** the recipient, items and totals shown match that order and no hard-coded sample buyer or product
  appears
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `shows the real order: recipient, items and totals`

#### Scenario: Shipping an order gives feedback

- **WHEN** the seller confirms "Giao cho Chuồn Chuồn" on a paid order
- **THEN** the confirm button is pending then disabled, a success toast appears, and the status `Tag` and
  `Stepper` show Shipped after revalidation
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `confirms, then closes with a toast`

#### Scenario: Shipping failure is reported

- **WHEN** `shipOrderAction` returns `{ ok: false, error }`
- **THEN** an `Alert` with the error stands in the dialog, no toast appears and the order status is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `a failure keeps the Modal open with an Alert and no toast`, `contexts/ordering/order/internal/order/transitions_test.go` `TestUpdateOrderStatus_EveryPairForTheSeller`

#### Scenario: Unknown order is a not-found state

- **WHEN** a seller opens `/seller/orders/does-not-exist`
- **THEN** the seller `not-found.tsx` renders a `Result` with a link to `/seller/orders`
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `an unknown order is a not-found state`

#### Scenario: Print hides chrome

- **WHEN** the seller activates "In phiếu"
- **THEN** only the packing slip is printed, without the settlement card, the header actions or a toast
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `hides the sidebar and the mobile top bar when printing`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `prints the packing slip and nothing outside it`, `e2e/tests/e2e/features/seller/seller_cockpit.feature` `Order detail shows the real order and shipping gives feedback`

#### Scenario: The hand-over asks for no code

- **WHEN** the seller hands an order over, from a row or from the order page
- **THEN** no field asks for a code and the toast names the code that was made
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `asks for no code and shows the one that was made`

#### Scenario: The parcel tab is loaded, awaited or unavailable

- **WHEN** the shipment tab is opened for a shipped order with a parcel, without one, and while `logistics` is down
- **THEN** it shows the parcel and its steps, then "Đang chờ tạo kiện", then "Chưa tải được hành trình" beside the order
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `the parcel tab: loaded, awaited, unavailable`

#### Scenario: The parcel is read only in its tab

- **WHEN** the order page is opened on the items or returns tab, or for an order without a tracking number
- **THEN** `GetTracking` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `reads the parcel only in its tab`

#### Scenario: A cash order on the road is not paid

- **WHEN** a seller opens a shipped cash order that is not delivered
- **THEN** "Đang giao hàng" is the current step and "Đã thanh toán" is not reached
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/fulfilment.test.ts` `a cash order on the road is not paid`

#### Scenario: A delivered order reads Đã giao

- **WHEN** a shipped order has a delivery time
- **THEN** its status reads "Đã giao" and it is not yet "Đã hoàn thành"
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `a delivered order reads Đã giao`

#### Scenario: A lost parcel does not say that stock went back

- **WHEN** a seller opens an order that was cancelled because its parcel was lost
- **THEN** the page says that the stock was not added back
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `a lost parcel does not say that stock went back`

#### Scenario: The returns are not printed

- **WHEN** the seller prints from the returns tab
- **THEN** no return and no wallet amount of it is printed
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `prints no return with what the wallet paid`

#### Scenario: The list asks before it hands over

- **WHEN** the seller presses "Giao cho Chuồn Chuồn" in a row
- **THEN** a dialog names the order and nothing is sent until it is confirmed
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/seller_cockpit.feature` `The order list asks before it hands an order over`, `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `offers the hand-over only for an order to ship, and asks first`

#### Scenario: Only an order to ship offers the hand-over

- **WHEN** an online order waits for its payment, and another order is paid or cash on delivery
- **THEN** only the paid and the cash order offer the hand-over, in the list and on the page
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `offers the hand-over only for an order to ship, and asks first`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `offers no hand-over for an order that waits for its payment`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `offers the hand-over for a cash order`

#### Scenario: A hand-over without an answer

- **WHEN** the hand-over call throws, or its gateway call brings no answer
- **THEN** the dialog stays open and says that no result came
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `a call that throws is a failure in the Modal`, `apps/seller/src/features/order/actions.test.ts` `says that no result came: %s`
