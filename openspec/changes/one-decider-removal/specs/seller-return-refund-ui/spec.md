## MODIFIED Requirements

### Requirement: The seller handles an order's returns from the order page

The seller's order page (`/seller/orders/{id}?tab=returns`) SHALL list the order's returns, read through the gateway
with `ListOrderReturns`. Each return SHALL show its reason, its refund amount and its status label (`Chờ duyệt`,
`Đã duyệt`, `Đã từ chối`, `Đã chấp nhận hoàn tiền`). The page SHALL offer these actions, however the order was paid:

| Status | Actions |
|---|---|
| `PENDING` | `Duyệt` (approve), `Từ chối` (reject) |
| `APPROVED` | `Hoàn tiền` (refund, behind a confirmation), `Từ chối` (reject) |
| `REJECTED` | none |
| `REFUND_DECIDED` | the steps of the cash (`cash-refund-claims`), else none |

When the order was never paid online (its `paid_at` is empty, e.g. cash on delivery), the confirmation of `Hoàn tiền` SHALL name the cash that the
seller gives back and say that Agora does not transfer it.

When the gateway reports `auto_refund_at` for an `APPROVED` return, the page SHALL show that date in Vietnam time as the
time the system decides the refund if the seller does nothing. It SHALL compute no date of its own.

Each action SHALL call only `DecideReturn` or `ReportCashPaid` through the gateway. The storefront SHALL NOT call `CreateGoodwillRefund`
for a return, and no storefront code SHALL report a refund as done without a gateway call. When an action fails, the
page SHALL show the error and the return's status as the gateway reports it.

#### Scenario: The seller approves a return from the order page

- **WHEN** the seller opens the returns tab of an order with a `PENDING` return and clicks `Duyệt`
- **THEN** the return reads `Đã duyệt` and offers `Hoàn tiền` and `Từ chối`
- **AND** a reload shows the same
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: The seller refunds an approved return and it reads refunded

- **WHEN** the seller clicks `Hoàn tiền` on an `APPROVED` return of 200000 on a credited paid order of 500000 and
  confirms
- **THEN** the return reads `Đã chấp nhận hoàn tiền` with no action left
- **AND** within the settle window `GetPayment` for the order through the gateway reads a refunded amount of 200000
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: The seller rejects a pending return

- **WHEN** the seller clicks `Từ chối` on a `PENDING` return
- **THEN** the return reads `Đã từ chối` with no action left
- **AND** the payment's refunded amount is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestDecideReturnRejectedStaysTerminal`

#### Scenario: A COD return shows that its refund is handled outside the system

- **WHEN** the seller opens the returns tab of a cash-on-delivery order, never paid online, whose return is `APPROVED`, clicks `Hoàn tiền` and confirms
- **THEN** the confirmation names the cash and not the xu, the return reads `Đã chấp nhận hoàn tiền`, and `Đã trả` is offered
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `refunds a cash return after a confirmation that names the cash`, `apps/seller/src/features/seller/returnActions.test.ts` `calls decideReturn only, then revalidates`

#### Scenario: Refunding a return that is no longer approved shows the error

- **WHEN** the seller has the returns tab open on an `APPROVED` return, the return is rejected through the gateway
  meanwhile, and the seller clicks `Hoàn tiền` and confirms
- **THEN** the page shows an error
- **AND** after a reload the return reads `Đã từ chối`, with no refund on the payment
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The seller sees when the system refunds an approved return

- **WHEN** the seller opens the returns tab with an `APPROVED` return whose `auto_refund_at` is 2026-12-26T03:00:00Z, and one without `auto_refund_at`
- **THEN** the first shows the date 26/12/2026 with the time 10:00 and the second shows no date
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `shows the automatic refund date of an approved return`
