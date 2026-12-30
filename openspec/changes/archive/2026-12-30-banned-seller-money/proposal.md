## Why

A payout that was requested before a ban is still paid: the decision looks only at the balance, and the payout queue does not show the ban. Step M3 of `plans/core-entities/shop.md`; the owner decided that this money is frozen and that staff release or reject it.

## What Changes

- `payment` keeps the account status from `identity.events`, in a consumer group of its own that starts at the beginning of the topic.
- A banned seller cannot request a payout, and paying out needs an explicit release by a person, which is audited.
- The payout queue shows the ban and asks for the release.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-payout-holdback`
- `admin-payout-queue-ui`

## Impact

Contract: `release_banned`, `seller_banned`, refusal reason `SELLER_BANNED`. `payment`: migration 0003, one dead-letter topic. Release order: one release with `payout-after-returns`, in the calls named there, because both contract changes are one commit; `platform` goes first, and `edge` and `admin` move with `payment`, because an older gateway drops the new fields.

## Non-goals

- Paying out money that was never requested. It stays frozen until the ban is lifted.
- A suspended seller: the ban is the only frozen state.
- The permission `payout.decide`: step P6 renames the scope `admin` here.

## Non-functional requirements

- One more indexed read per request and decision, one query for a page of the queue.
- A ban that was sent before the first start is applied as long as the topic still holds it.

## Data classification

User id, status, time of the change. The row is deleted when the account is erased. The group handles `UserStatusChanged` and `UserErased` in the order of the topic, so a late status cannot come back.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Money of a banned seller | Elevation: a service pays it out | Only a user with the scope `admin` may set `release_banned` |
| Release | Repudiation | The audit entry holds the release |
| Decision | Tampering: a ban at the same moment | Status and decision use the seller lock |
