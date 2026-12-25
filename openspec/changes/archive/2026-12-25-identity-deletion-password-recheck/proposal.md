## Why

`RequestAccountDeletion` checks the password, asks `order` and `payment` for open obligations, and only then locks the user row. A password
that the owner replaced in between still scheduled the deletion and revoked the session of the owner. `Login` and `ChangePassword`
already compare the checked hash again under the row lock; the archived change `identity-erased-account-guards` left this call out.

## What Changes

- The transaction that schedules the deletion compares the checked password hash with the stored one under the user row lock.
- A difference is answered like a wrong password (`PERMISSION_DENIED`). Nothing is scheduled and no session is revoked, also when a deletion is already pending.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `identity-account-deletion`

## Impact

`identity` only. No contract, migration or configuration change.

## Non-goals

- `CancelAccountDeletion` still asks for no password.
- The obligations are not read again under the lock; the erasure sweeper checks them before it erases.

## Non-functional requirements

- One more read by primary key inside the scheduling transaction, on the row that it already holds.
- The lock is taken after the obligation calls, so a slow upstream holds no row lock.

## Data classification

No new data. The password hash is compared in memory and is not logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Account of the owner | Tampering: a caller with the stolen old password schedules the deletion while the owner replaces it | The hash is compared again under the row lock |
| Session of the owner | Denial of service: the late request revokes the session that changed the password | The comparison comes before the revocation, in the same transaction |
| Password state | Information disclosure: the answer tells that the password was just replaced | The same error as for a wrong password |
