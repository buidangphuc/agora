## Why

The privacy review of `referral` (P1-41, `design.md`) found one place that keeps the raw id of an erased user without a legal question behind it. A share link to a shop has the seller's user id as its target. When another person made the link, the erasure of the seller leaves it: `ResolveShareLink` answers with the id to anyone who has the code, and links with an owner are never purged.

## What Changes

- The erasure of a user deletes the share links whose target is the shop of that user, in the erasure transaction.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `referral-user-erasure`

## Impact

`referral`: one statement in the erasure. No migration, contract or setting. The person who shared the shop no longer sees that link in the own list; the shop page behind it is gone already.

## Non-goals

- `promotion`: its half of the review waits for K12.
- The findings for the DPO in `design.md`.
- A link made after the erasure by someone who already knows the id.

## Non-functional requirements

- The delete uses the index on the target of a link.

## Data classification

`share_links.target_id`, `og_title` and `og_image_url` hold a user id (personal data) when the target is a shop. They now end with the account.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Erased seller | Information disclosure: a public call returns the id | The link is deleted with the account |
| Links to other targets | Tampering: the erasure deletes too much | Only the kinds `shop` and `seller` with exactly this id; a test keeps the others |
