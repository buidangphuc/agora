## Why

A seller cannot answer a review. A buyer who reads a complaint does not learn how the shop dealt with it.

## What Changes

- `EngagementService.ReplyToReview` stores one final reply per review, written by the seller of the review, with at most 500 characters and the text check of reviews.
- `Review` carries the optional `reply`.
- The table `review_replies`, and its rows in the erasure of a seller.
- `/seller/{id}/reviews` lists the reviews of a listing with a reply form. The product page shows the reply.

## Capabilities

### Modified Capabilities
- `review-integrity`, `engagement-review-contract`, `engagement-user-erasure`, `engagement-sdk-runtime`, `edge-route-policy`, `review-ui`.

## Impact

`contracts/platform/engagement/v1`, `contexts/community/engagement` (migration `0004_review_replies`), `edge/gateway`, `apps/buyer`, `apps/seller`, `e2e`.

## Decisions

- One reply without an edit, under the same rule as the review. The chat exists for a conversation.
- The seller is the one stored on the review, taken from the verified order, not the owner in the `seller_listings` projection.
- A hidden review answers a reply with `NotFound`, as the other review calls do.
- No event and no notification: `notification` does not read `engagement.events` today.

## Non-goals

- Replies to replies, edits, and replies by an admin.
- A list of the unanswered reviews of all listings.

## Non-functional requirements

- Concurrency: the primary key on the review id decides between parallel replies.
- Performance: the reply is read with the page of reviews by its primary key.

## Data classification

The reply is public text of a seller. It is deleted when the seller is erased. The seller id is stored and not returned.

## Threat model

- Spoofing: the caller comes from the token, and the seller from the stored review. The request names neither.
- Tampering: no call changes a reply.
- Information disclosure: the refused text is not logged. Markup in a reply is shown as text.
