## Why

`identity` publishes `UserRoleGranted` when a buyer becomes a seller, and no service reads it. The stored role and the audit entry
`auth.become_seller` already record the grant.

## What Changes

- **BREAKING**: `UserRoleGranted` leaves `platform.identity.v1`, and `BecomeSeller` writes no outbox row. No service reads the event.
- The proof that a grant happens once moves from the outbox row to the state: one stored role, one audit entry.
- `ReferralRewardReleased` stays: the packages K7 and K8a will read it.

## Capabilities

### Modified Capabilities
- `identity-seller-onboarding`
- `identity-handoff-contract`
- `order-user-erasure`

## Impact

`contracts`, `identity`, one test of `order`. No migration and no new setting.

## Non-functional requirements

- `BecomeSeller` writes one row less; the time of the call does not grow.

## Data classification

Personal data: the event carried a user id. After this change the grant is stored in `users` and in the audit trail only.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Record of the grant | Repudiation: the event was a second trace | the audit entry is written in the same transaction and the grant fails without it |
| Seller role | Elevation of privilege: two calls at the same time | the row lock and the status check stay; the test counts roles and audit entries |
