## Why

There is one role `admin`, and it opens everything. The voucher RPCs even ask for `admin` and `promotion.admin` together, so a team that runs vouchers would also get account locks, KYC files and payouts. Step P1 of `plans/core-entities/staff.md`: the owner of the marketplace makes a group with a few permissions, and its members see and do only that.

## What Changes

- `identity` gets groups of staff: tables, a package `staff`, `StaffService`, the role `staff`. The permissions of the groups of a person travel in the `scopes` claim.
- The catalogue of permissions is code: `contracts/testdata/staff-permissions.json` and `packages/go/pkg/staffperm`. The owner (role `admin`) holds all of it.
- Taking a right away revokes the sessions of the person in the same transaction. Tokens of staff and of the owner live 15 minutes.
- `promotion` and the edge policy ask for `voucher.*` and `campaign.*` in place of `admin` + `promotion.admin`.
- The admin app has one list of areas. Menu, start page and guard come from it. New pages "Nhân viên" and "Nhóm quyền".

## Capabilities

### New Capabilities
- `staff-access`
- `admin-area-navigation`

### Modified Capabilities
- `promotion-access-control`
- `promotion-admin-audit`
- `edge-route-policy`

## Impact

Contract: `StaffService`, three audit actions, one target type. `identity`: migration 0002. `promotion`, `gateway`, `apps/admin`, `packages/web/session`. Release order: `audit`, `identity`, then `growth` with `edge`, then `admin`; the owner signs in again after `identity`.

## Non-goals

- Changing or archiving a group, ending employment, a new one-time password, a second owner: step P2.
- Every other area stays with the scope `admin`, so only the owner can use it.
- Ads and the xu report keep `promotion.admin`.
- Group leads, end dates, a second person for an action.

## Non-functional requirements

- Sign-in and refresh cost one more indexed query.
- A removed right stops within 5 seconds by design (session denylist), and within 15 minutes when Kafka is down.
- The token of the owner stays below 1.8 KB.
- An older `identity` on the new schema gives a staff account no scope.

## Data classification

Names, phone numbers and addresses of employees are personal data and stay in `users`. The group tables hold user ids only. The audit entry holds group ids, permission names and counts, never a phone number, address or password. The one-time password is returned once and is never logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Rights | Elevation: somebody gives themselves more | Only the owner holds `staff.manage`; the server refuses a group that contains it, a service-only scope or an unknown name |
| Removed right | Elevation: a sign-in at the same moment signs the old rights | Roles and permissions are read under the lock that the removal takes |
| Staff account | Elevation: a suspended member keeps rights | Any status but `active` drops all permissions |
| Work account | Elevation: it becomes a seller or hops to another app | `BecomeSeller` and hand-off refuse the role `staff` |
| Grants | Repudiation | Every grant is audited first and fails closed |
| New area | Information disclosure: a page without a guard | A path that is not in the list of areas is refused, and a test reads every page file |
