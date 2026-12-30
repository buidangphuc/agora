## Why

The owner can create groups and staff, and nothing more: a group cannot be changed, a person who leaves keeps an account, a forgotten password has no way back, and there is one owner only. Step P2 of `plans/core-entities/staff.md`.

## What Changes

- Change and archive a group; end and restore employment; a new one-time password; a second owner, with the rule that one active owner always remains.
- `SetUserStatus` refuses staff, because `StaffService` manages them. An owner or staff member cannot request the deletion of the account.
- The admin app gets a page for one person and one for a group.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `staff-access` (new in the open change `staff-groups-voucher-team`; this change only adds)
- `admin-area-navigation` (the same)
- `user-enforcement`
- `identity-account-deletion`
- `edge-route-policy`

## Impact

Contract: 7 RPCs, two fields of `StaffMember`, six audit actions. `identity`: no new table. Release order: `audit`, `identity`, `edge`, `admin`. Archive `staff-groups-voucher-team` before this change.

## Non-goals

- Several names for owners with different rights, end dates, a second person for an action.
- Labelers on the staff page: step P8.
- Erasing the data of a person who left: the audit log names the account, and the owner has no such right today.

## Non-functional requirements

- A change of a group locks the group and then its members by id. A group with 200 members is changed in one transaction.
- Every change that takes a right away ends the sessions in the same transaction.

## Data classification

No new personal data. One-time passwords are returned once and never logged. Audit entries hold ids, permission names and counts.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Marketplace | Denial of service: no owner is left | All active owners are locked before one is taken away; an owner cannot be banned, ended or deleted |
| Account of a person who left | Elevation: the old password works after a restore | Restoring sets a new one-time password |
| Removed permission | Elevation: a sign-in at the same moment | Members are locked, and a sign-in reads the rights after that lock |
| Second owner | Elevation: a seller becomes an owner | Only an active staff account may become one |
| Grants | Repudiation | Audit first, fails closed |
