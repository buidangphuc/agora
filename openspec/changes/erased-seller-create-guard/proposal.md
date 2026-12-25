## Why

An access token lives one hour. After the erasure of an account, a token that is still valid can create a listing, a bundle or a shop page in `listing`, because the erasure leaves no mark there. Nothing deletes that data a second time, and the shop page holds a name. A `UserStatusChanged` that arrives after the erasure writes the raw user id to `seller_status_applied` again, because the two events have separate consumer groups.

## What Changes

- The erasure of a seller writes a mark to the new table `erased_sellers`: the SHA-256 of the user id and the time.
- Creating a listing or a bundle and saving a shop page look for the mark under the lock per seller that the erasure takes, in the transaction of the write. A marked seller gets `PERMISSION_DENIED`.
- A status event of a marked seller is recorded as processed and stores nothing else.
- The reservation sweeper deletes a mark after 14 days, the retention of `processed_events`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `domain-seller-erasure`

## Impact

`listing`: migration `0005_erased_sellers`, the store, the sweeper and the error table. No contract change, no new setting.

## Non-goals

- Images uploaded with the old token stay in storage (P2-TL-IMAGES).
- Sellers erased before this change are not marked.
- `Create` and `CreateTx` without a cap are not guarded: no code of the service calls them.
- A status event that is delivered later than 14 days after the erasure finds no mark and stores the id.
- No call to `identity` on each write.

## Non-functional requirements

- One look-up by primary key more per created listing, whose lock existed before. A bundle and a shop page take the lock and the look-up in a transaction of their own.
- Writes of one seller wait for each other and for the erasure of that seller only.
- The lock is taken before any row, so a write and an erasure cannot deadlock.

## Data classification

`user_hash` is a pseudonym of a user id (personal data). It has no secret key: user ids are random UUIDs and cannot be guessed back, but someone who has an id can test it. It is deleted after 14 days. The raw id is neither stored nor logged for this. The legal basis and the period are question DL-5 to the DPO.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Erased seller | Elevation: a token that outlives the account stores new personal data | The write is refused under the lock of the erasure |
| Marked sellers | Information disclosure: the table tells who was erased | Only a SHA-256 of a random UUID, deleted after 14 days |
| Sellers | Denial of service: a wrong mark blocks a shop | The mark is written only in the erasure transaction and rolls back with it |
