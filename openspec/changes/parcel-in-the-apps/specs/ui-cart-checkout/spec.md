## MODIFIED Requirements

### Requirement: Payment outcome is a Result page

`/checkout/pay/mock/[attemptId]` SHALL stand for the page of a provider: it SHALL show the amount, the method and the number of orders of the attempt, with "Thanh toán thành công" and "Thanh toán thất bại" (both pending-aware: disabled while the action runs, only the pressed one loading). Both SHALL lead to `/checkout/pay/return?attempt=<id>`. The return page SHALL read the outcome with `GetPaymentAttempt` and SHALL NOT use any other parameter of its address. While the outcome is open it SHALL ask again every 2 seconds, at most 45 times, and SHALL tell the buyer not to pay again. It SHALL then render `Result status="success"` with "Xem đơn hàng" and "Tiếp tục mua sắm" when every order is paid; a warning that the rest is returned when only some or none of the orders took the money; an error or a notice with "Thử lại" and "Xem đơn hàng" for a failed, expired or replaced attempt. An order that was cancelled SHALL show on `/checkout/pay/[id]` a `Result` that explains that stock was released. A missing order or attempt SHALL render `Result status="404"` with a link to `/account/orders`. Unauthenticated users SHALL be redirected to `/login`.

#### Scenario: Successful payment shows the success Result

- **WHEN** the buyer presses "Thanh toán thành công" on the page of the mock provider
- **THEN** both buttons are disabled while pending, and afterwards the return page shows a success `Result` with a link to the order list and the order status becomes PAID
- **VERIFIED BY**: `apps/buyer/src/features/payment/PaymentSimulator.test.tsx` `disables both buttons while pending and loads only the pressed one`; `apps/buyer/src/features/payment/PaymentOutcome.test.tsx` `shows a success Result with links to the orders and home`; `contexts/ordering/order/internal/events/payment_test.go` `TestPaymentConsumer_IdempotentDoubleConsume`

#### Scenario: Failed payment offers recovery

- **WHEN** the buyer presses "Thanh toán thất bại", or the attempt expired or was replaced
- **THEN** a `Result` names the case and offers "Thử lại" to the pay page and "Xem đơn hàng" to the order
- **VERIFIED BY**: `apps/buyer/src/features/payment/PaymentSimulator.test.tsx` `goes to the result page`; `apps/buyer/src/features/payment/PaymentOutcome.test.tsx` `offers to pay again`

#### Scenario: The return page waits for the server

- **WHEN** the buyer comes back before the callback arrived, with `outcome=paid` in the address
- **THEN** the page says that it waits, asks the server until the payment is settled, and stops after 45 questions
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/attempt-pages.test.tsx` `believes the server and not the address`; `apps/buyer/src/features/payment/PaymentOutcome.test.tsx` `asks the server until the payment is settled`; `apps/buyer/src/features/payment/PaymentOutcome.test.tsx` `stops asking after a while and tells the buyer not to pay again`

#### Scenario: Money that not every order took is explained

- **WHEN** an attempt is settled and only some, or none, of its orders are paid
- **THEN** the page says so and says that the rest of the money is returned, without a button to pay again
- **VERIFIED BY**: `apps/buyer/src/features/payment/PaymentOutcome.test.tsx` `says that the rest is returned`; `apps/buyer/src/features/payment/domain/attemptOutcome.test.ts` `from the attempt`

#### Scenario: An attempt belongs to its buyer

- **WHEN** a guest or another buyer opens the page of an attempt, or the address names no attempt
- **THEN** the guest goes to `/login` and the others see not found
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/attempt-pages.test.tsx` `is hidden from guests and from other buyers`; `apps/buyer/src/app/(checkout)/checkout/pay/attempt-pages.test.tsx` `hides an attempt of another buyer and sends a guest to login`

#### Scenario: Saga compensation is explained

- **WHEN** the payment step is forced to fail and the saga cancels the order
- **THEN** the page says that the order was cancelled, with the shared words of its reason for the buyer ("Agora đã hủy đơn hàng này.")
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order cancelled by an admin failure is explained by its reason`, `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestForceFailSagaStoresAdminReason`, `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestForceFailSaga_CleanFailReportsSuccess`

#### Scenario: Unknown order id

- **WHEN** the buyer opens `/checkout/pay/does-not-exist`
- **THEN** a `Result status="404"` with a link to `/account/orders` is rendered
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `calls notFound for an unknown order`, `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `not-found renders a 404 Result linking to /account/orders`
