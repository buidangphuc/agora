## Why

The preferences form of the buyer app offers a daily or weekly digest ("Tần suất tổng hợp"). `notification` stores the choice,
but no scheduler reads it and no digest is ever sent: the only channel is the in-app inbox. The form promises something the
product does not do.

## What Changes

- **BREAKING** `NotificationPrefs.digest_freq` and the enum `DigestFrequency` leave the contract; number 2 and the name stay reserved.
- `notification` drops `BundleDigest`, `BucketDigest`, `ListUsersByDigestFreq` and, by migration `0004`, the column
  `notification_prefs.digest_freq` with its index.
- The preferences form loses the select, and the server action and the gateway function lose the parameter.

## Capabilities

### Modified Capabilities
- `notification-service-runtime`, `ui-account`

## Impact

`contracts`, `notification`, `apps/buyer`. `gateway` forwards the message unchanged and only needs a rebuild. Build
`notification`, `gateway` and `buyer` together.

## Non-goals

- No digest is built.
- The per-type switches keep their keys and their defaults.

## Non-functional requirements

- One column and one index less on every preferences write; no new query and no new dependency.
- `contracts/buf.yaml` excepts one file and only the rules the deletion trips.

## Data classification

No new data. The stored digest choice of each user is deleted.

## Threat model

- No new input and no new caller. The preferences RPCs still take the owner from the session.
- The migration drops a column that no other table refers to.
