## MODIFIED Requirements

### Requirement: Every online-pay order of a checkout can be paid

After placing with an online method the frontend SHALL send the buyer to `/checkout/pay/<first order id>` without starting a payment itself. For a PENDING online order the pay page SHALL show the sum and the codes of every unpaid order of the same `checkout_id` with the same method whose deadline has not passed, and one button "Thanh toán". The button SHALL call `StartPayment` with these orders and SHALL follow the returned address only when it is a path of the shop or an https address. When the other orders cannot be read, the page SHALL pay the opened order alone. A COD, non-PENDING or not-owned order SHALL offer no payment. A COD checkout SHALL start no payment.

#### Scenario: Checkout coherence: placing an online order goes to the first pay page
- **WHEN** `CreateOrder` returns two orders for method MOCK_MOMO
- **THEN** `checkoutAction` returns `paymentUrl = /checkout/pay/<orders[0].id>`, starts no payment, and COD returns `/account/orders?success=1`
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `online checkout returns the first pay page without creating a payment`

#### Scenario: Checkout coherence: the pay page creates a missing transaction
- **WHEN** a buyer opens `/checkout/pay/<id>` for their PENDING online order without a transaction and presses "Thanh toán"
- **THEN** opening the page starts nothing, and the press starts one payment, which creates the transaction
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order without a transaction can be paid`

#### Scenario: Checkout coherence: the pay page does not create a payment where none is due
- **WHEN** the order is COD, or CANCELLED, or PAID
- **THEN** the page shows the state of the order and no payment button, and no payment is started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `no transaction is created for COD or closed orders`

#### Scenario: Checkout coherence: another buyer's order is never paid
- **WHEN** `GetOrder` answers PermissionDenied or NotFound for the order id
- **THEN** the pay page answers 404, no payment is read and none is started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order of another buyer is not found and not paid`

#### Scenario: Checkout coherence: the next unpaid order of the checkout is offered
- **WHEN** a buyer opens the pay page of an order of 330000 VND whose checkout has another unpaid order of 120000 VND, a paid one, a COD one and an expired one
- **THEN** the page shows 450.000 and the codes of the two unpaid orders, and "Thanh toán" starts one payment for exactly these two
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `one payment covers every unpaid order of the checkout`

#### Scenario: Checkout coherence: the buyer goes to the page that payment names
- **WHEN** `StartPayment` returns a path of the shop, an https address, or `//evil.example`
- **THEN** the browser follows the first two, and for the third stays on the page with an error
- **VERIFIED BY**: `apps/buyer/src/features/payment/PayButton.test.tsx` `starts one payment for every order and follows a page of the shop`; `apps/buyer/src/features/payment/PayButton.test.tsx` `leaves the shop for a page of the provider`; `apps/buyer/src/features/payment/actions.test.ts` `does not follow an unsafe address`

#### Scenario: Checkout coherence: a failed lookup of the next order does not break the pay page
- **WHEN** `ListBuyerOrders` fails while rendering the pay page of an order that has a `checkout_id`
- **THEN** the page renders and "Thanh toán" starts a payment for this order alone
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `a failed lookup of the other orders still pays this one`

#### Scenario: Checkout coherence: both orders of a two-shop checkout are payable
- **WHEN** a buyer places a two-shop MOCK_MOMO checkout, presses "Thanh toán" on the pay page and pays once at the mock provider
- **THEN** both orders reach status PAID, each has exactly one payment transaction, and a COD two-shop checkout starts no payment
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/checkout_coherence_ui.feature` `Checkout coherence: both orders of a two-shop checkout are payable`; `contexts/payment/payment/internal/store/schema_pg_test.go` `TestStoreRefusesSecondOpenTransactionForOneOrder`; `apps/buyer/src/features/order/actions.test.ts` `Checkout coherence: placing an online order goes to the first pay page - COD returns no pay page and no payment is created`; `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `cod order offers no online payment`

#### Scenario: Checkout coherence: pay now works for an order without a transaction
- **WHEN** a buyer clicks "Thanh toán ngay" on `/account/orders` for a PENDING online order that has no transaction
- **THEN** the pay page shows the amount and the button "Thanh toán" (status 200, not a 404)
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order without a transaction can be paid`
