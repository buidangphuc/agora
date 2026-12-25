## ADDED Requirements

### Requirement: The order detail shows the money that goes back

The buyer's order detail SHALL list each refund of an online payment that goes back through the provider, with its amount and "Đang chuyển tiền về" or, once the provider confirmed it, "Đã chuyển tiền về". A transfer that failed SHALL read "Đang chuyển tiền về", because an administrator completes it. A refund without a provider or with an applied amount of 0 SHALL NOT be listed.

#### Scenario: Provider refund: the order shows whether the money was sent
- **WHEN** an order has one refund that the provider confirmed and one that is under way
- **THEN** the detail shows "Đã chuyển tiền về" and "Đang chuyển tiền về" with their amounts
- **VERIFIED BY**: `apps/buyer/src/features/payment/OrderRefunds.test.tsx` `says whether the money is on its way or was sent`

#### Scenario: Provider refund: a failed transfer is not shown as an error
- **WHEN** a transfer has failed 10 times
- **THEN** the buyer reads "Đang chuyển tiền về" and no error
- **VERIFIED BY**: `apps/buyer/src/features/payment/OrderRefunds.test.tsx` `does not tell the buyer about a try that failed`
