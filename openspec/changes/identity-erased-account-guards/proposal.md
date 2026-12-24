## Why

Tests written against the current specs found races and gaps around erased accounts and concurrent KYC submissions:

- A login that read the account before the erasure committed still got a session, a token with the old roles, and a session row with an IP address.
- `SetUserStatus` on an erased account overwrote `deleted`, so the account left its final state and a false `UserStatusChanged` event was published.
- `ListUsers` reported an erased account as `USER_STATUS_UNSPECIFIED`, and the filter `USER_STATUS_DELETED` returned users of every status.
- A KYC document uploaded after `UserErased` through a presigned URL that was still valid stayed in storage for ever, because the grant row that the sweeper needs was already deleted.
- Two concurrent `SubmitKyc` calls of one user both stayed current, so the 90-day retention never started for the older documents. A submission that started first and finished last was the current one, but the status came from the other one.

## What Changes

- The session insert of `Login` and of a hand-off redeem refuses an erased account under the row lock. The caller gets the answer for an unknown user or code, and nothing is recorded.
- `SetUserStatus` on an erased account is `FAILED_PRECONDITION` without an audit event.
- `ListUsers` reports and filters `USER_STATUS_DELETED`.
- `UserErased` keeps the upload grants of the user without the owner and as unused, until the abandoned-grant sweep has deleted the object and the row.
- `SubmitKyc` calls of one user commit one after another, and the last one is both the current and the latest submission.

Two race fixes ship on the same branch without a delta. `CreateSessionForPassword` compares the password hash that the login checked with the stored one under the row lock, as `auth` already requires for a login that races a password change. An address write locks the user row, so concurrent calls leave at most one default address; no requirement text changes.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `user-enforcement`
- `identity-account-deletion`
- `kyc-documents`

## Impact

`identity` and `verification`. No contract, migration or configuration change.

## Non-goals

- The login history that a request writes after its own session or password check is not changed.
- The abandoned-grant margin and the sweep interval are not changed.

## Non-functional requirements

- The erased check reads the row that the session insert already locks: no extra query.
- `SubmitKyc` takes one lock per user after the storage check, so a slow storage call does not hold up another submission. The lock is always taken after the grant rows, so two submissions cannot deadlock.
- A late upload is gone at the first hourly sweep that runs more than 1 hour after the grant expired.

## Data classification

No new data. The object key of a kept grant contains the user id (personal). It stays at most until the first successful sweep after the grant expired plus 1 hour.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Erased account | Elevation: a login that overlaps the erasure keeps a token with the old roles | The session insert reads the status under the row lock and refuses `deleted` |
| Erased account | Information disclosure: the refusal tells that the account existed | `Login` and `RedeemHandoffCode` give the same answer as for an unknown user or code |
| Final state of an account | Tampering: an admin call brings an erased account back | The status is checked before the audit event and again under the row lock |
| Identity documents of an erased user | Information disclosure: a late upload is never deleted | The grant stays for the sweeper, which deletes the object and then the row |
| Kept grants | Tampering: a grant of an erased user is used for a new submission | The grant has no owner, so `SubmitKyc` refuses it |
