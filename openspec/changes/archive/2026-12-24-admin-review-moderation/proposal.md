## Why

The only control that hides a review is on the buyer product page, shown to a buyer session that carries the scope `admin`. Moderation
belongs to the admin app, which has its own session, menu and guards, and which already lists the reports that lead to a bad review.

## What Changes

- The admin app gains `/admin/reviews`: the visible reviews of one listing, a star filter, pages of 20 and a hide dialog with a required
  reason. The menu gains "Đánh giá".
- A report row in the cases inbox links to the reviews of the reported listing.
- **BREAKING** The buyer product page loses the hide control, for every session.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `admin-moderation-ui`: the review page and the link from a report.
- `review-ui`: the requirement on the hide control is replaced by its opposite.

## Impact

`apps/admin`, `apps/buyer` and `e2e`. No contract, service, data or configuration change: `ListReviews` and `HideReview` exist, and both
the gateway and `engagement` already require the scope `admin` for `HideReview`.

## Non-goals

- No way to show a hidden review again. It needs a new RPC and a new fact, and analytics and the feature store count a hidden review as final.
- No list of reviews over all listings: a report names a listing, so an admin finds a review through its listing.

## Non-functional requirements

- One render makes one `ListReviews` call, and a second one only when the asked page is past the end.
- Every gateway call of the page has a limit of 5 seconds. A hide is sent once per confirmation; sending it again is harmless, because the
  service keeps the first hide.
- No new dependency.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| author name, comment, photos | shown on `/admin/reviews` | personal, already public on the product page | judge the review | not stored |
| hide reason | sent to `engagement`, which stores and audits it | business record | explain the decision | as today |

The reviewer id and the order id reach neither the page nor a log. The reason is not logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Reviews of a listing | Elevation: a seller hides bad reviews | The page and the action check the scope; the gateway and `engagement` refuse `HideReview` without `admin` |
| Trust in moderation | Repudiation: an admin hides a review without a trace | `engagement` writes the audit entry before it hides, and refuses when the audit log is down |
| The admin's browser | Tampering: a review holds markup, or a photo address that is a script or a tracker | Text is rendered as text; a photo is a link the admin chooses to open, only for `http` and `https`, without referrer |
| Reviewer identity | Disclosure: an admin page shows who wrote a review | The page shows the public name only |

Residual risk: a wrong hide stays. The dialog says that hiding cannot be undone.

## Rollout and rollback

The admin page ships before the buyer control goes, as separate commits. Rollback is a revert; no data changes.
