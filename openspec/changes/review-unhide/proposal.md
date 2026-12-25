## Why

An admin who hides the wrong review cannot undo it. The review stays out of the shop rating, the search rating and the recommendation features for good.

## What Changes

- `EngagementService` gets `UnhideReview` (admin, with a reason, audited first) and `ListHiddenReviews` (admin, without the moderator's id).
- `engagement` publishes the new event `ReviewUnhidden` with the new rating in the same transaction. Hide and unhide take their time from the database clock after the lock of the listing.
- `analytics` stores the fact `review_unhidden`.
- `item_popularity@v3` and `als_interactions@v4` replace the versions before them: only the latest hide or unhide counts. All readers move to the new versions.
- `/admin/reviews` gets the view "Đã ẩn" with a "Hiện lại" dialog.

## Capabilities

### Modified Capabilities
- `review-moderation`, `review-hidden-event`, `engagement-review-contract`, `engagement-sdk-runtime`, `edge-route-policy`, `audit-query-contract`: the two RPCs, the event and the audit action.
- `analytics-review-hidden`, `hidden-review-exclusion`, `governed-datasets`, `feature-materialization`, `gbdt-ranking-training`, `recommendations`: the fact and the new versions.
- `admin-moderation-ui`: the hidden view.

## Impact

`contracts/platform/engagement/v1`, the audit catalogue, `contexts/community/engagement`, `edge/gateway`, `contexts/analytics/analytics`, `contexts/ai/{featurestore,recsys,ai}`, `infra/gitops/platform/{featurestore,recsys}`, `apps/admin`, `e2e`.

## Decisions

- A new event and a new fact, not an edit of the old fact: the history is append-only, and an older as_of still gives the older answer.
- Equal times of a hide and an unhide keep the review hidden.
- `spec review-ui` does not change: the buyer app has no moderation control.

## Non-goals

- A list of the hidden reviews of all listings.
- Showing a review again by its seller.

## Non-functional requirements

- Order of release: `analytics` skips an event type it does not know, so it is built and started with `engagement`, not after it.
- After the merge the local feature volume, the Redis feature keys and the promoted model are rebuilt once, because the versions change.
- Performance: the hidden list is paged and reads one listing.
- No database migration.

## Data classification

No new personal data. The hide reason is moderator text and is shown to admins only. `ReviewUnhidden` holds two ids and a time.

## Threat model

- Elevation of privilege: both RPCs need the `admin` scope at the gateway and again in `engagement`.
- Repudiation: the audit event is written before the change; without it the review stays hidden.
- Information disclosure: the moderator's id is in no response and no event, and the reason is not logged.
