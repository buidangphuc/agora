## Why

An admin rejects or bans a listing and the seller finds out only when the listing is missing. The `ListingChanged` event already
carries the status, the reason code and the time of the decision, and `notification` already consumes it.

## What Changes

- `notification` sends the seller one `SYSTEM` notification for each approval, rejection and ban, with the reason and a link to the
  edit page of the listing.
- The new table `listing_decision_seen` (migration `0003_listing_decision_seen`) keeps the time of the last decision per listing, so
  a replayed event or a later price edit tells nothing again.
- A hold through the enforcement against the seller tells nothing here: the account has its own process.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `notification-service-runtime`: a seller is told about each moderation decision once.

## Impact

`contexts/messaging/notification` (listing consumer, one table). `listing`, its event and the contract stay as they are.

## Non-goals

An appeal against a ban, a mail, and a notice for reports on shops, reviews or chat.

## Non-functional requirements

- One more statement per `ListingChanged` with a decision, in the transaction that already exists.
- At most one notice per decision under delivery at least once.

## Data classification

`listing_decision_seen` holds a listing id and a time, no personal data. The notification holds the title of the seller's own listing
and the reason text; it is deleted with the user like every notification.

## Threat model

- Asset: the internal note and the screen flags of a moderation. The event does not carry them, so the notice cannot leak them.
- Abuse: a seller provokes notices with edits. An edit does not change `decided_at`, so it sends nothing.
- Access: the notification belongs to `seller_id` of the event and only that user reads it.
- Residual risk: an admin who bans a single listing with the reason `seller_enforcement` sends no notice. The admin app does not
  offer that reason.

## Rollout and rollback

A listing decided before this change has no row. Its next event that still has one of the three statuses sends the notice of that
older decision once. There is no production data. The down migration drops the table.
