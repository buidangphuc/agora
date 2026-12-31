## Why

A new chat message shows only at the next poll, up to 4 seconds later, and every open conversation asks the gateway every
4 seconds whether anything changed. The gateway already has a live room per thread with an access check, but nothing publishes
into it: it does not read `chat.events`.

## What Changes

- `gateway` reads `chat.events` without a consumer group, so every replica reads every partition, and tells the open room of
  the thread that a message arrived. The hint holds the message id only.
- The buyer app opens one live stream for the open conversation and reads the newest page again on each hint. While the stream
  is open the poll runs every 30 seconds instead of every 4.
- A lost stream is opened again with a growing wait. After 5 failures in a row the app keeps to the 4-second poll.
- A hidden tab closes the stream and stops the poll; it reads the newest page again when it is shown.
- A sent message that the server has not returned yet stays on the screen during a refresh. A message that could not be sent
  is removed at once.
- New setting `CHAT_EVENTS_TOPIC` of `gateway` (default `chat.events`). No proto change, no migration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `edge-stream-and-http-policy`: what the live room of a thread delivers.
- `gateway-service-runtime`: the chat feed as a part of the running gateway.
- `chat-service`: how the buyer app keeps an open conversation up to date.

## Impact

- `gateway`: new package `internal/chatfeed`, `internal/app`, `internal/config`, `.env.example`, README, FEATURES.yaml.
- `buyer`: the chat screen, README.
- `chat`: README, FEATURES.yaml. No code change.
- `units.yaml`, `docs/architecture/CONTEXT_MAP.md`, `infra/gitops/platform/infra/redpanda.yaml`: gateway is a second reader.
- `e2e`: one new scenario.

## Non-goals

Live updates of the thread list and an unread badge in the header; push for the other rooms; a shared broker between replicas.

## Non-functional requirements

- A message shows in the open conversation of the other participant within 3 seconds in normal operation. It passes the chat
  outbox first, which takes 1 to 2 seconds.
- One stream per tab. A hint makes one read of at most 50 messages; hints that arrive during a read are joined into one more.
- Kafka being down changes neither the readiness of a caught-up gateway nor the rooms. The poll finds what the feed missed.
- `gateway_chat_feed_up`, `gateway_chat_feed_lag` and `gateway_chat_feed_skipped` show the state of the feed.

## Rollout and rollback

`gateway` and the buyer app can be deployed in any order: without the feed the 30-second poll finds new messages, and an older
buyer app ignores the rooms. A deployed environment needs the buyer app and the gateway on one site, so that the browser sends
the `session` cookie, and an ingress that does not buffer event streams.

## Data classification

`chat.events` holds personal data (message text, participant ids). The feed keeps none of it: only the message id leaves the
process, to a room that is open to the two participants. Log lines hold the partition and the offset, no id and no text.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Message text | A hint leaks text or a participant to someone else | The hint holds the message id only, and the room keeps its participant check |
| Message text | Records of the topic reach the log | A skipped record is logged by partition and offset |
| Gateway | A malformed record stops the feed for every thread | The record is skipped and counted |
| Gateway and chat | Clients of a failing gateway reconnect in a tight loop | Growing wait, stop after 5 failures, and the open is charged to the rate limit |
