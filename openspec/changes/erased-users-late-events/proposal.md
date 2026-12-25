## Why

`UserErased` and the other events of a user reach a consumer through different topics, consumer groups and retries, so an older event can be handled after the erasure. `promotion`, `referral` and `recsys` then create the data of the erased user again, and nothing deletes it a second time:

- `promotion` stores a voucher state row and issues a new-user voucher on a late `UserRegistered`, and a state row on a late referral verdict.
- `referral` stores the registration, the first-order row, a referral and a reward on a late `UserRegistered` or `OrderCompleted`.
- The nearline consumer of `recsys` writes the recent listings and category affinities of the user.
- A verdict sweep of `promotion` that overlaps the erasure leaves a usable voucher.

`analytics` and `eval` already remember erased users by a keyed hash.

## What Changes

- The erasure of each of the three units remembers the user by HMAC-SHA256 of the user id, without expiry.
- An event of a remembered user stores nothing, is counted or logged without the user, and its offset is committed.
- The look-up and the write are one step with respect to the erasure: a lock per user in Postgres, a watched key in Redis.
- `promotion` deletes the voucher state before it deactivates vouchers, so the erasure waits for a running verdict sweep.
- New setting `ERASURE_TOMBSTONE_SECRET` in the three units, with the meaning it has in `analytics`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `promotion-user-erasure`
- `referral-user-erasure`
- `ml-stores-erasure`

## Impact

`promotion` and `referral` (one migration each), `recsys` (one Redis key), the local compose stack, the Vault seed of the cluster. No contract change.

## Non-goals

- Users erased before this change are not remembered.
- Calls of an erased user with an access token that is still valid are not checked.
- A `recsys` training run that read its dataset before the erasure and publishes after it is not checked.

## Non-functional requirements

- Two statements by primary key more per consumed event in Postgres, two commands more in Redis.
- Events of one user do not wait for each other. They wait only for the erasure of the same user, and the erasure for them.
- The lock of a user is taken before any row, so an event and an erasure cannot deadlock.
- The store of remembered users grows by one row or set member per erased user.

## Data classification

`user_hmac` is a pseudonym of a user id (personal data under a key that only the service holds). It is kept without expiry, only to refuse late events. The raw id is neither stored nor logged for this.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Erased user | Information disclosure: a late event brings the data back | The event is refused under the lock or watch that the erasure takes |
| Remembered users | Information disclosure: the table tells who was erased | Only HMAC-SHA256 under a secret; the secret is required in staging and prod |
| Remembered users | Tampering: a changed or empty secret makes every remembered user unknown | An empty secret is refused at boot; the README names the effect of a change |
| Referral rewards | Repudiation: a referrer misses the reward of an invitee who was erased before the order event | Accepted: the reward row would hold the id of the erased invitee |
| Consumers | Denial of service: a skipped event blocks the partition | A skip is a success, so the offset is committed |
