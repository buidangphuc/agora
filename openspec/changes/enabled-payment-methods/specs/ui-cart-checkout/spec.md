## MODIFIED Requirements

### Requirement: Shipping and payment steps

The Vận chuyển step SHALL show the single available option "Giao hàng tiêu chuẩn" pre-selected, with its
fee as a `PriceTag` or a "Freeship" `Tag` when the fee is 0, computed by the existing rule (subtotal >=
500000 free; Ho Chi Minh and Ha Noi 20000; otherwise 35000). The Thanh toán step SHALL render
`PaymentOptionsGrid`: one `Radio` card per payment method that `ListPaymentMethods` returns and the app knows,
with title and description, one selectable at a time, keyboard operable (arrow keys), default COD, selection
stored in `?pay=`. Cash on delivery SHALL always be offered. A `?pay=` that is not offered SHALL become COD, and
the confirm step SHALL then say that the chosen method is not available and that the order is paid on delivery.
When `ListPaymentMethods` fails, the step SHALL offer COD only and SHALL say that online payment is not available.

#### Scenario: Free shipping above the threshold

- **WHEN** the cart subtotal is 500000 or more
- **THEN** the shipping step shows a "Freeship" `Tag` and the summary shipping row shows 0
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `shows Freeship in the group and the summary when every group ships free`

#### Scenario: Payment method is one-of-many and keyboard operable

- **WHEN** the buyer focuses the payment grid and presses the Down arrow
- **THEN** the next method is selected, exactly one method is checked, and `?pay=` reflects it
- **VERIFIED BY**: `apps/buyer/src/features/order/PaymentOptionsGrid.test.tsx` `selects the next method with the Down arrow and mirrors it to ?pay=`

#### Scenario: Payment grid wraps on mobile

- **WHEN** the Thanh toán step is rendered at 375px width
- **THEN** the method cards are one per row, none overflows the viewport horizontally, and each is at least
  44px tall

#### Scenario: Payment methods: only the listed methods are offered

- **WHEN** `ListPaymentMethods` returns COD and MOCK_BANK
- **THEN** the Thanh toán step shows exactly those two cards
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `offers only the payment methods the payment service lists`

#### Scenario: Payment methods: a method that is not offered becomes cash on delivery

- **WHEN** the buyer opens the confirm step with `?pay=2` (MoMo) and `ListPaymentMethods` returns COD only
- **THEN** the step shows "Thanh toán khi nhận hàng (COD)", says that the chosen method is not available, and
  places the order with COD
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `confirms with cash on delivery when the chosen method is not offered`

#### Scenario: Payment methods: a failed list leaves cash on delivery

- **WHEN** `ListPaymentMethods` fails while the Thanh toán step renders
- **THEN** the step shows the COD card only and the text "Thanh toán trực tuyến hiện không khả dụng."
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `offers cash on delivery only when the methods cannot be read`
