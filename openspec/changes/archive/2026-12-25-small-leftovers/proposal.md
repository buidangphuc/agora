## Why

A few small defects and stale notes were left by earlier work. A second sign-up event with a later time makes an account look younger, which opens the
window for redeeming a code. The welcome panel makes five calls for every buyer, also when the account is far too old for it. `GetListingStock` answers
an anonymous caller with a hint about its request.

## What Changes

- `referral` keeps the earliest registration time, and its two dead-letter topics get names that say which topic they serve.
- The welcome panel reads the account age first and stops there for an old or unknown account.
- `search` checks the caller of `GetListingStock` before the request.
- The contract says that the cart and checkout amounts are whole VND; gaps G3 and G5 close.

## Capabilities

### Modified Capabilities
- `referral-service`, `frontend-welcome-checklist`, `search-stock-read-model`

## Impact

`contexts/growth/referral`, `contexts/catalog/search`, `apps/buyer`, comments in `contracts`, the topic lists, documents. No message, table or RPC changes.

## Non-goals

- No lock on the referee when a code is redeemed: the unique `referee_id` already refuses the second row.
- No repair for an order event that arrives before the sign-up event; it needs an outage longer than the time from sign-up to a completed order.
- No currency field on carts and quotes: the marketplace sells in VND only.

## Non-functional requirements

- Four gateway calls less per page for a buyer whose account is older than 14 days. A new buyer waits for one more round trip.

## Data classification

No new data is collected, stored or sent.

## Threat model

- An account cannot become eligible for a referral code again through a replayed sign-up event.
