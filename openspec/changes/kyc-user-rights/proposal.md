## Why

Checking seller documents and setting the status of an account both need the scope `admin`, so nobody can do one of them without every other right. Step P5 of `plans/core-entities/staff.md`; the customer page of step P7 needs `user.view`.

## What Changes

- Five staff permissions: `kyc.view`, `kyc.open_document` (sensitive), `kyc.decide`, `user.view`, `user.set_status` (sensitive). Each of the four that act needs its `view`.
- `verification`, `identity` and the gateway ask for them instead of `admin`. The second gate of the gateway, `requireAdmin` in `verification.go`, goes; the policy map is the only one.
- Admin app: the area "Xác minh người bán" with `/admin/kyc`, which leaves `/admin/cases`; the old tab redirects. The user page asks for `user.view`, its actions for `user.set_status`.

## Capabilities

### New Capabilities
- `kyc-user-staff-access`: who of the staff reads and decides on seller documents and on accounts

### Modified Capabilities
- `edge-route-policy`
- `admin-area-navigation` (new in the open change `staff-groups-voucher-team`; this change only adds)
- The present requirements that name `admin` for these calls: `user-enforcement`, `user-enforcement-edge`, `admin-user-enforcement-ui`, `admin-kyc-queue-ui`, `kyc-audit`, `kyc-documents`, `verification-runtime`, `trust-contract`, `trust-legal-contract`, `identity-service-runtime`, `seller-cod-flags`, as far as their text changes

## Impact

Contract: comments of the RPCs and the permission catalogue; no message changes. No migration. Release order: `identity`, then `edge admin`; the owner signs in again after `identity`. Archive `staff-groups-voucher-team`, `staff-management`, `order-team-rights`, `typed-value-sets` and `phone-email-login` before this change.

## Non-goals

- `GetAccountStats` and `CreateLabeler` keep `admin` until step P8.
- The customer page, search of orders by person: step P7.
- The other tabs of `/admin/cases`.
- A second person for a ban.

## Non-functional requirements

- No new call and no new query.
- Every change and every opened document is audited first and fails closed, as today.

## Data classification

Restricted: identity documents, shown through a link of short life to `kyc.open_document` only, each one audited. Personal: display name and masked login of an account, shown to `user.view`. No new data is stored, and nothing new is logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Identity documents | Information disclosure: a member who only sorts the queue opens files | `kyc.open_document` of its own, asked at the edge and in the service, audited per file |
| Own documents | Elevation: staff approve their own submission | The present refusal stays |
| Accounts | Elevation: a member of the user team bans or restores staff or an owner | `SetUserStatus` keeps refusing staff and owners as a target |
| Rights | Elevation: a permission name in the token of a service | Staff permissions count only for a principal of type user; a service keeps its own scope `verification.read` |
