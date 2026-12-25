## Why

Each click on "Chia sẻ" stores a new row in `share_links`, for visitors too, and nothing ever removes one. A user cannot see or take back a link
they shared.

## What Changes

- Sharing the same target with the same utm pairs again returns the stored link. Visitors share one link per target and utm.
- A daily job deletes links without an owner that nobody used for 180 days. Invite links and links with an owner stay.
- `ListMyShareLinks` and `DeleteShareLink` for the owner, and the section "Link đã chia sẻ" on `/account/referral`.
- Erasure clears the key of a link together with its creator.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `sharing-service`: one row per link, the daily job, the two RPCs.
- `edge-route-policy`: two routes.
- `frontend-referral-invite`: the section with the links.

## Impact

- `contracts/platform/sharing/v1`, `contexts/growth/referral`, `edge/gateway`, `apps/buyer`. Migration `0006_share_link_lifecycle` of `referral_db`.

## Decisions

- The key is computed in Go, because a long utm set does not fit in a normal index.
- A repeated share counts as a use. Otherwise a visitor could get a link that the job deletes on the same day.
- The list shows invite links too, for their clicks, without a delete.
- The list shows the kind of target and links to it. It does not load listing titles, which would need another call per page.

## Non-goals

- A limit on links with invented utm values; the rate limit of the gateway and the daily job bound them.
- The preview texts, which still name another brand (`sharelink.go`, `defaultOgMeta`).
- Merging the double links that exist already. They keep working; they have no key.

## Non-functional requirements

- Performance: one insert as before; a repeated share needs one more indexed write.
- Operability: the job logs how many links it deleted.
- Compatibility: additive contract.

## Data classification

- `dedupe_key`: a hash that covers the creator's user id, personal while the user exists; cleared at erasure. `last_used_at`: internal, no visitor
  is recorded.
- The list shows a user only the own links.
- Privacy review: storage goes down (one row instead of many, unused rows end). Visitors now share one click count. No new field leaves the platform.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Links of others | Tampering: deleting a foreign link | owner check in the DELETE; the same `NOT_FOUND` as for an unknown code |
| Creator of a link | Information disclosure: probing who made a link | no RPC returns the creator; a foreign code is `NOT_FOUND` |
| Table size | Denial of service by repeated shares | one row per creator, target and utm; the daily job; the rate limit |
| User id after erasure | Information disclosure through the hash | the key is cleared with the creator |
