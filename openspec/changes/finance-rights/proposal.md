## Why

Payouts, refunds, wallets and payments all need the scope `admin`, so nobody can work on money without every other right. A wallet and a payment can be read by RPC but have no screen. Step P6 of `plans/core-entities/staff.md`.

## What Changes

- Eight staff permissions in the new area `finance`: `payout.view`, `payout.decide` (sensitive), `refund.view`, `refund.decide` (sensitive), `payment.view`, `payment.refund` (sensitive), `wallet.view`, `xu.view`. Each of the three that act needs the `view` of the same name.
- `payment`, `promotion` and the gateway ask for them instead of `admin` and `promotion.admin`. A staff permission counts only for a principal of type user. A service still resolves a payout with `payment:write`.
- `ProcessMockPayment` is for the buyer only.
- `ListPayoutHistory` read by staff masks the account number of a decided payout, as `ListPayouts` does. Today an admin gets it in full.
- Admin app, area "Tài chính": payouts, refunds as a menu page of its own, and three new pages: `/admin/payments` (one payment by order or payment id, its refunds, the refund form), `/admin/wallets` (balance and ledger of one seller) and `/admin/xu` (moved from the voucher page).

## Capabilities

### New Capabilities
- `finance-staff-access`: who of the staff reads and decides on money
- `admin-finance-lookup-ui`: the pages for one payment, one wallet and the open xu

### Modified Capabilities
- `admin-area-navigation` (new in the open change `staff-groups-voucher-team`; this change only adds)
- `edge-route-policy`, `admin-payout-queue-ui`, `admin-refund-audit`, `payment-access-control`, `payment-service-runtime`, `payment-cumulative-refunds`, `seller-payout-holdback`, `xu-account` and each other present requirement that names `admin` or `promotion.admin` for these calls, as far as its text changes

## Impact

Contract: comments of the RPCs and the permission catalogue; no message changes. No migration. Release order: `identity`, then `payment growth edge admin`; the owner signs in again after `identity`.
Archive `staff-groups-voucher-team`, `staff-management`, `order-team-rights`, `kyc-user-rights`, `provider-refunds`, `banned-seller-money`, `payment-provider-flow` and `checkout-xu-ui` before this change.

## Non-goals

- Search of payments or wallets by name, phone or amount: only by exact id.
- `CreateAdCampaign` and the other ad calls keep `promotion.admin` until step P8.
- A second person for money actions.
- Paying out money that a banned seller never asked for.

## Non-functional requirements

- Each page makes at most three calls to the gateway per view; none is made without the permission.
- Every decision and every staff refund is audited first and fails closed, as today.
- One opened refund form is one refund id, so a repeat after a timeout never refunds twice.

## Data classification

Restricted: bank account number and name of a seller, shown in full only for a pending payout to `payout.view`. Confidential: balances, ledger, payments and refunds of one person. No new data is stored; ids stay out of the logs. The new pages send no referrer.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Money of a seller | Elevation: a member who only sees the queue pays out | `payout.decide` of its own at the edge and in the service |
| Money of the marketplace | Tampering: a double click or a retry after a timeout refunds twice | One refund id per opened form; the service applies an id once and never more than the remainder |
| Bank account | Information disclosure through the history of a seller | `payout.view` is needed and decided payouts are masked |
| Rights | Elevation: a permission name in the token of a service | Staff permissions count only for a principal of type user |
| Traceability | Repudiation: a staff refund takes the unaudited path of a seller | The staff branch hangs on `payment.refund`, and the same condition writes the audit entry; a member who sells the order too takes the audited path |
