## Why

Every chat thread was titled "Sản phẩm" and had no picture, although the chat service already reads the listing to check its
owner. `SendMessage` accepted any message type and any payload, and the buyer app printed the payload of a listing card as raw
JSON. `quick_replies` was a table that nothing writes, so the sellers' own replies it promised did not exist.

## What Changes

- A new thread stores the listing's title and first image key, from the `GetListing` response that names the seller.
- The buyer app shows the picture in the thread list and header, and no longer prints a card's payload.
- `SendMessage` refuses an unknown type, a listing card without a listing, and a payload that is not JSON of at most 4 KiB.
- Quick replies are the same built-in list for every seller. Migration `0002_drop_quick_replies` drops the table.
- Erasing a seller empties the title and image key of their threads, in the transaction that replaces their messages.
- The contract comment of `ListQuickReplies` says what it returns. No other proto change, no new RPC, no new configuration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `chat-service`: product of a thread, rich message rules, built-in quick replies, second migration.
- `chat-user-erasure`: the product of an erased seller's threads is cleared.
- `ai-interaction-events`: a scenario no longer speaks of a seller-configured chip.

## Impact

- `chat`: `internal/upstream`, `internal/chat`, `internal/rpc`, `internal/store`, one migration, README, FEATURES.yaml.
- `buyer`: the chat screen and its gateway module, FEATURES.yaml.
- `e2e`: one new scenario.
- Threads created earlier keep the old title.

## Non-goals

Refreshing the title or picture of an existing thread; letting sellers write their own quick replies; checking that the
listing of a card exists; live push.

## Non-functional requirements

- Creating a thread still makes one `GetListing` call with the same timeout.
- Listing titles have at most 200 characters, so they fit the 255 characters of `chat_threads.listing_title`.

## Rollout and rollback

Run the migration together with the new code: code older than this change fails `ListQuickReplies` once the table is gone. The
down migration restores the empty table.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| listing title, image key | `chat_threads` (`chat`) | written by the seller; public while the listing is | show which product a thread is about | with the thread, until the seller is erased |

`quick_replies` held no data and is dropped. No new personal data is sent or logged. The title is
free text of the seller, so `UserErased` for the seller clears it with the image key; the buyer app then falls back to the
icon and the listing id. Erasing the buyer keeps them.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Chat storage and the event topic | Oversized or malformed payloads | 4 KiB limit and a JSON check before anything is stored |
| Consumers of a message | An unknown type they cannot handle | Only the three known types are accepted |
| Title of a thread | A buyer sets a misleading title | It comes from the listing service, never from the request |
| Draft listings | Reading a title through a thread | `GetListing` runs as the buyer, so an invisible listing stays not found |
| Text of an erased seller | The snapshot outlives the deleted listing | `UserErased` empties title and image key; a replay changes nothing |
| Thread existence and rules | A stranger probes with malformed messages | The participant check runs first |
