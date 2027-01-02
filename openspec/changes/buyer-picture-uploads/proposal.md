## Why

A buyer cannot upload a review picture or dispute evidence: no upload route accepts a buyer, and engagement checks only the form of a key. This is package GLUE-UPLOADS of `plans/ui-system/plan.md`.

initiative: ui-system

## What Changes

- `CreatePictureUpload` of engagement answers a signed upload address per picture (JPEG, PNG or WebP, 5 MiB), routed by the gateway.
- A key is accepted only from the user who got it, for its purpose, after the object exists with the type and size asked for.
- Two buckets: `review-pictures` is read by object only, `dispute-evidence` is private and encrypted.
- `Review.media_links` gives public addresses; `Dispute.evidence_links` gives 5-minute signed links to the claimant and `dispute.view`, never to the seller.
- Erasing an account deletes the objects.
- Migration `0004_picture_uploads`, storage settings, compose and cluster buckets.

## Capabilities

### New Capabilities
- `buyer-picture-uploads`.

## Impact

`contexts/community/engagement`, `engagement.proto`, the gateway, `infra/compose`, `infra/gitops`. Screens that send pictures and show them are package BUYER-FORMS and the dispute screens of R3.

## Non-goals

- The upload screens and the pictures on the staff screens.
- Screening the content of pictures.
- Sweeping objects that were uploaded and never used, before the account is erased.

## Non-functional requirements

- A form with pictures costs one query and one object `HEAD` per key; a list of disputes signs links in memory.
- The picture bytes go from the browser to the object store, not through a service.

## Data classification

Personal data: pictures of a dispute (may show names, addresses and documents) and of a review, and the table of upload grants (user id). Evidence is confidential: private bucket, encrypted at rest, read by the claimant and dispute staff. Review pictures are public. Retention: until the account is erased; review pictures stay with the anonymised review.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Dispute evidence | Information disclosure to the seller or a stranger | Private bucket; links are signed only after the party check, never for the seller; 5-minute lifetime |
| Dispute evidence | Spoofing with the key of another user | The grant names the user and the purpose; another key is refused before money is held |
| Bucket of review pictures | Information disclosure by listing | The anonymous policy is `s3:GetObject` only; keys are random and hold no user id |
| Upload address | Tampering with another type or a larger file | Content-Type and length are signed; the stored object is checked again before the key is accepted |
| Attached picture | Tampering: the owner writes the object again while the address still lives | Accepted risk: same owner, type and size, for at most 10 minutes |
| Object store | Denial of service by many uploads | 30 unexpired addresses per user, 5 MiB each, on top of the rate limit of the gateway |
| Signed addresses | Information disclosure in logs | Errors drop the signed URL; the storage ingress has no access log |
