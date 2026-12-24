## Why

`GetThreadMessages` returned the oldest page first, and the buyer app asks only for the first page of 50. From the 51st
message on, a new message never appeared in the conversation, neither after a reload nor through the refresh every 4 seconds.

## What Changes

- Page 1 of `GetThreadMessages` holds the newest messages, and each further page holds the messages before them. Inside a page
  the order stays oldest first. Messages with the same time are ordered by id.
- The buyer app shows a "Xem tin nhắn cũ hơn" button when the thread has older messages, and adds the older page above the
  loaded messages without moving what the reader sees.
- The refresh merges by message id, so older messages that were loaded stay on the screen.
- No proto change, no migration, no new configuration. `next_cursor` stays the next page number.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `chat-service`: which messages a page of a thread holds, and how the buyer app shows a long thread.

## Impact

- `chat`: the query in `internal/store`, README, FEATURES.yaml.
- `buyer`: the chat screen, its server actions and its gateway module, FEATURES.yaml.
- `gateway`: no change. The live-room check asks for one message and reads only the status of the answer.
- `e2e`: one new scenario.

## Non-goals

Live push of new messages; paging of the thread list and of the search; keeping an unsent message on the screen during a
refresh.

## Non-functional requirements

- One page still costs one count and one query with `LIMIT`, on the index `(thread_id, created_at)`.
- The refresh stays one call every 4 seconds for the open thread, however many older pages are loaded.
- Opening a thread still loads at most 50 messages.

## Rollout and rollback

`chat` and the buyer app can be deployed in any order: an older buyer app shows the newest 50 messages, and a newer one with
an older `chat` shows the oldest 50, as before. No data changes.

## Data classification

No new field, store, event or log line. Message text goes to the same two participants as before.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Messages of a thread | A stranger pages through older messages | Every page passes the same participant check, before the query |
| `chat` database | A client asks for huge or invalid pages | The page size stays capped at 100; an unreadable cursor means page 1 |
| The open conversation | An older page that arrives after a switch to another thread is mixed into it | The page is dropped unless the thread and its cursor are still the ones it was requested for |
