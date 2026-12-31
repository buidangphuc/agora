## Why

- `notification` builds sentences for people in Go, so a reader cannot choose the language and the service holds copy.
- The texts it stores hold names and message text inside sentences, so erasure has to replace whole sentences.

## What Changes

- Listing, chat and referral notices are stored and answered as `code` and `params` with an empty title and body. Migration `notification/0003` adds both columns.
- Erasing a sender sets the params of its notices to `sender_erased` only.
- A shop without a name gives no name instead of "Shop #" with a part of the id.
- The account mail texts are a table by language with the one language Vietnamese; the mails do not change.
- The notices of orders keep title and body until the money design moves them.

## Capabilities

### Modified Capabilities
- `buyer-notifications`
- `notification-order-work`
- `notification-service-runtime`
- `notification-user-erasure`
- `shop-screens`
- `typed-app-values`

## Impact

`notification`, one contract comment and the buyer app, the only reader of the notices. `notification`, `gateway` and the buyer app ship in one release: an older buyer app shows a coded notice as an empty row. The migration only adds columns with defaults, so the version before it still runs. That version's erasure does not clear `params` (see Threat model). Stored notices have code 0 and show their texts as before.

## Non-goals

- The notices of orders, returns, refunds and payouts.

## Non-functional requirements

- No new call or query. A notice row grows by one integer and a small JSON value.

## Data classification

`params` holds the name of a sender and up to 120 characters of a message, which `title` and `body` held before. Both are cleared on erasure and deleted with the account of the recipient. Neither is logged.

## Threat model

- No new RPC, caller or permission. `ListNotifications` still returns only the rows of its caller.
- Erasure that clears only title and body would leave name and text in `params`; the erasure writes `params` in the same statement and its test reads the column.
- The version before `0003` erases only title, body and sender. If it handles `UserErased` for a coded chat notice, after a rollback or during a rollout overlap, name and excerpt stay in `params` with no sender, and no later erasure finds the row. For the release, no old `notification` pod consumes `identity.events` once the new one writes. After a rollback, set `params` of the rows with code 20 and no `actor_id` to `{"senderErased": true}`. There is no production data.
- A name or message text is data for the reader and never a template: the reader fills placeholders in one pass.
