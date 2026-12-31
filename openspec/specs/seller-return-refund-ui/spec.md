# seller-return-refund-ui Specification

## Purpose
Defines the storefront RMA flow once the faked refund is gone. The seller approves, rejects and refunds returns from
the order page and sees the refund the payment actually applied. The buyer follows the return's status. No page
claims money moved unless the payment says so.

## Requirements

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

### Requirement: The seller sees the refund the payment actually applied

The seller's order page SHALL show the order payment's status and its refunded amount out of the payment amount,
read through the gateway with `GetPayment`. Each `REFUND_DECIDED` return of an order paid online SHALL show one of three states:

- `Đang xử lý hoàn tiền` (processing), until the payment lists a `RETURN` refund for that return;
- `Đã hoàn <applied amount>` once the payment lists that refund;
- `Chỉ hoàn được <applied amount>` once the payment lists that refund with an applied amount below its requested
  amount.

When the payment cannot be read, the page SHALL say so in place of the payment summary and SHALL still list the
returns and their actions. In that case each `REFUND_DECIDED` return of an order paid online SHALL read `Đang xử lý hoàn tiền`.

#### Scenario: A refunded return shows processing until the payment applies it

- **WHEN** `payment` is stopped and the seller refunds an approved return of 200000 on a credited paid order of
  500000 from the returns tab
- **THEN** the return reads `Đã chấp nhận hoàn tiền` and `Đang xử lý hoàn tiền`, and the payment summary says the payment could
  not be loaded
- **AND** after `payment` is started again and the page is reloaded within the settle window, the return reads
  `Đã hoàn 200.000₫` and the payment summary reads 200.000₫ refunded of 500.000₫
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `reads processing and says the payment is unavailable when it cannot be read`, `reads processing until the payment lists the refund`, `reads the applied amount once the payment lists the refund`

#### Scenario: A return refunded only in part says how much was refunded

- **WHEN** the seller rejected a return of 300000 on a credited paid order of 500000, then gave 400000 back as a goodwill
  refund, the buyer then opens a dispute on the rejected return, and staff rule for the buyer, which gives the 100000
  that are left
- **THEN** after a reload within the settle window, the return reads `Chỉ hoàn được 100.000₫`
- **AND** the payment summary reads 500.000₫ refunded of 500.000₫
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `says how much was refunded when the applied amount is lower`; `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_ClampsAfterADirectRefund`

### Requirement: The buyer follows a return without a refund control

The buyer's order page SHALL list the order's returns and their status, read through the gateway with
`ListOrderReturns`, so they are still shown after a reload. For an `APPROVED` return with `auto_refund_at` it SHALL show that
date in Vietnam time as the latest time of the refund, and a `REFUND_DECIDED` return SHALL read
`Đã chấp nhận hoàn tiền` with the state of its cash, if any. It SHALL offer no refund control. The storefront's faked
refund helper SHALL be removed.

#### Scenario: The buyer sees the return status without a refund button

- **WHEN** the buyer requests a return on a paid order, the seller approves and refunds it, and the buyer reloads the
  order page's returns tab
- **THEN** the return reads `Đã chấp nhận hoàn tiền`
- **AND** the page has no `Hoàn tiền` button in any return state
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/return_refund_ui.feature` `The seller refunds an approved return and it reads refunded`

#### Scenario: Return endings: The buyer sees the refund date and the outside refund

- **WHEN** the buyer opens the returns tab with an `APPROVED` return whose `auto_refund_at` is 2026-12-26T03:00:00Z and a `REFUND_DECIDED` return with owed cash
- **THEN** the first shows the date 26/12/2026 with the time 10:00, the second reads `Đã chấp nhận hoàn tiền` and names the cash that the seller owes, and neither has a refund control
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `dates the refund online and the latest approval of a cash refund`
