## Why

A buyer cannot upload a review picture or dispute evidence: no upload route accepts a buyer, and engagement checks only the form of a key. This is package GLUE-UPLOADS of `plans/ui-system/plan.md`.

initiative: ui-system

## What Changes

- `CreatePictureUpload` of engagement answers a signed upload address per picture (JPEG, PNG or WebP, 5 MiB), routed by the gateway.
- A key is accepted only from the user who got it, for its purpose, after the object exists with the type and size asked for, and no later than 30 minutes after the address expired.
- An address writes its object once: the client sends `If-None-Match: *`.
- A sweep, every 10 minutes, removes the object of an address that expired an hour ago and that no review or dispute holds.
- Three buckets: `review-pictures` is read by object only; `dispute-evidence` and `hidden-pictures` are private and encrypted.
- Hiding a review moves its pictures to `hidden-pictures` by a server-side copy and showing it moves them back; `reviews.picture_location` (migration `0005_picture_location`) records where they are, and a job finishes a move that stopped.
- `Review.media_links` gives public addresses once the object is public, and in `ListHiddenReviews` 5-minute signed links for private pictures; `Dispute.evidence_links` gives 5-minute signed links to the claimant and `dispute.view`, never to the seller.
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
- Taking back a copy that a browser already holds of a picture that was public.

## Non-functional requirements

- A form with pictures costs one query and one object `HEAD` per key; a list of disputes signs links in memory.
- The picture bytes go from the browser to the object store, not through a service; a move is a copy inside the store.
- A hide or show moves at once; a move that failed is repeated within a minute once the store answers.

## Data classification

Personal data: pictures of a dispute (may show names, addresses and documents) and of a review, and the table of upload grants (user id). Evidence is confidential: private bucket, encrypted at rest, read by the claimant and dispute staff. Review pictures are public; those of a hidden review are confidential, private and encrypted at rest, and read by staff. Retention: a picture that nothing holds is removed about an hour after its address expired; evidence until the account is erased; review pictures, hidden ones too, stay with the anonymised review. The upload grant, without its user id after erasure, is removed by the same sweep.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Dispute evidence | Information disclosure to the seller or a stranger | Private bucket; links are signed only after the party check, never for the seller; 5-minute lifetime |
| Dispute evidence | Spoofing with the key of another user | The grant names the user and the purpose; another key is refused before money is held |
| Bucket of review pictures | Information disclosure by listing | The anonymous policy is `s3:GetObject` only; keys are random and hold no user id |
| Upload address | Tampering with another type or a larger file | Content-Type and length are signed; the stored object is checked again before the key is accepted |
| Attached picture | Tampering: the owner writes the object again while the address still lives | `If-None-Match: *` is signed, so the store answers 412 to a second write |
| Picture of a hidden review | Information disclosure by a link given out before | The object moves to a private bucket and the public one is deleted; `ListReviews` gives no link. A browser may keep what it already loaded, since the store sends no `Cache-Control`; no image optimiser, search document or event carries the picture. A key belongs to one review, so no shown review holds the same object |
| Picture of a hidden review | Tampering: the owner fills the public key again while the address lives | The private original is never copied over; the sweep of the expired grant deletes the new public object |
| Picture of a hidden review | Loss of the only copy by a move that stops or two that cross | Copy before delete, a source is deleted only after its copy is confirmed, only `NoSuchKey` counts as a missing object, `MOVING` or `CLEARING` until finished, one review per key, one advisory lock per review for hide, show, the job and the sweep |
| Hidden pictures | Information disclosure to a stranger | Private bucket; links are signed only for `review.view`, for 5 minutes, and are not logged |
| Address of an erased account | A late upload leaves a picture behind | The grant stays without the user id until the sweep has removed the object |
| Object store | Denial of service by many uploads | 30 addresses per user that the sweep has not removed yet, 5 MiB each, on top of the rate limit of the gateway |
| Signed addresses | Information disclosure in logs | Errors drop the signed URL; the storage ingress has no access log |
