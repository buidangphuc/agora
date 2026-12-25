## Why

Every click on an ad costs the seller money, also the click of a logged-out visitor and the tenth click of one person. A rival can empty a campaign's
budget in minutes. The owner decided: only a signed-in buyer costs money, once a day per campaign.

## What Changes

- `RecordAdClick` charges only the first click of a signed-in user per campaign and Vietnam day. Every other valid click is counted as free.
- `AdCampaign` gains `unbilled_clicks`, and the table of the seller app shows paid and free clicks in two columns.
- `promotion` stores a hashed key of who clicked for 2 days (migration `0006`).

## Capabilities

### Modified Capabilities
- `promotion-ads-serving`, `ui-seller`

## Impact

`contexts/growth/promotion`, `contracts` (one new field), `apps/seller`. The buyer app and `gateway` do not change: they already forward the session.

## Non-goals

- The token and its 30 minutes stay. No IP address and no browser id is used: both need consent and are easy to change.
- No invoice for ad spend. It needs a pricing decision.
- A rival with many accounts can still cause cost, one bid per account and day.

## Non-functional requirements

- One more insert per charged click, inside the transaction that already locks the campaign.

## Data classification

`clicker_key` is a SHA-256 of the campaign id and the user id. Somebody who knows a user id can compute it, so it is personal data. It is kept for at most
3 days, never logged and never returned. It belongs on the DPO list.

## Threat model

- Spoofing: the user id comes from the verified session that `gateway` forwards; a click without one is free.
- Replay: a token still works once, and more tokens on one day do not cost more.
- Race: the campaign row is locked before the day is checked, so parallel clicks of one buyer cost one bid.
