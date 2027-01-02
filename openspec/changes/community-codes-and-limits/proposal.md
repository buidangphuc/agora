## Why

Moderators and buyers give prose where a code is needed, most typed texts have no limit, pictures are pasted addresses, and a seller cannot read why a buyer disputes. This is package BE-COMMUNITY of `plans/ui-system/plan.md`.

initiative: ui-system

## What Changes

- Reason codes for hiding and showing a review and for opening a dispute (plan 5.2).
- The seller of the order reads the buyer's reason code and words, never pictures or a staff note.
- One limit per typed text, in the service and the table; contact screen for questions and answers.
- Review pictures and dispute evidence are upload keys, at most 5. Only the form of a key is checked, not that the object exists or who uploaded it.
- A report of OTHER needs a note.
- Every state and limit refusal has a reason; the gateway passes the limits.
- Migration `0003_codes_and_limits` cleans stored rows and adds the CHECKs.

## Capabilities

### New Capabilities
- `community-codes-and-limits`.

### Modified Capabilities
- `review-moderation`, `dispute-and-qa-access`, `dispute-escalation`, `listing-reports`, `trust-contract`, `engagement-sdk-runtime`.

## Impact

`contexts/community/engagement`, its migrations, `engagement.proto`, the gateway's public error metadata. The apps send no code yet: hiding, showing and disputing from the apps are refused, and pasted picture links are refused, until the R3 packages.

## Non-goals

- An upload route for buyers (`GetImageUploadUrl` needs `listing.write`). The change that adds it must put dispute evidence in a private bucket with short signed read links for the claimant and `dispute.view`, and put the uploader into the key or check the key against the uploader. The listing bucket allows anonymous download and must not hold evidence. Done by `buyer-picture-uploads`.
- Words of the codes and reasons (package WORDS).
- Erasing staff notes (package ERASE).

## Non-functional requirements

- No new read or call per request; the checks are in memory.
- The migration rewrites tables of dev size only.

## Data classification

personal data: the buyer's dispute words are now read by the seller of that order.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Dispute words | Information disclosure to another seller | `GetDispute` compares the defendant, `ListOrderDisputes` the seller of the order; tested with a second seller |
| Dispute pictures and staff note | Information disclosure to the seller | Both are emptied for a caller who is not the claimant or staff |
| Dispute and review pictures | Spoofing with the key of another user | Closed by `buyer-picture-uploads`: a key is taken only from the user who got it, for its purpose, once the object exists |
| Public text | Tampering or spoofing with contacts and links | Contact screen; pictures only as keys |
| Tables | Denial of service by huge texts | Limits in the service and CHECKs |
