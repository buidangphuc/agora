## Why

Any signed-in user could open the live room of any chat thread: the gateway checked only that the caller was signed in.
`StreamChat` had no time limit, so an upstream that stopped answering held the stream until the token expired. And the
cockpit left out sixteen of the RPC services the gateway forwards, so its total throughput was too low.

## What Changes

- Opening `chat:<thread id>` on `/api/events/live` asks the chat service whether the caller takes part in the thread. A
  stranger and an unknown thread get the same 403; when chat cannot answer the open fails with 503.
- `StreamChat` ends with `deadline_exceeded` when the upstream sends nothing for 45 seconds.
- The cockpit gets rows for promotion, referral, verification, analytics, audit and eval. The identity and ai rows count all
  their services.
- No proto change, no new RPC, no new configuration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `edge-stream-and-http-policy`: who may open a chat room; the idle limit of a stream.
- `ops-cockpit`: a row for every served service.

## Impact

- `gateway`: `internal/edge`, README, FEATURES.yaml.
- `e2e`: one new scenario.
- Opening a chat room now needs the chat service.
- The cockpit total rises, because it now counts services it left out.

## Non-goals

Publishing chat messages into the room: nothing broadcasts yet. Rules of the other rooms. A limit on open connections.

## Non-functional requirements

- One extra call per open of a chat room, under `CALL_TIMEOUT_SECONDS` with the usual read retry; none per event.
- 45 seconds is above the first-token limit of the ai unit (8 seconds per model by default), so fallback models have time.

## Data classification

| Field | Class | Handling |
|---|---|---|
| one message of the thread | personal | read by the gateway to learn the caller's access, discarded, never logged or sent |

No new field is collected or stored.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Live events of a thread | A signed-in stranger subscribes to it | The chat service decides, as the caller; a client cannot set the principal |
| Existence of a thread | Probing ids by the answer | The same 403 for a foreign and an unknown thread |
| Live events while chat is down | Access without a check | The open fails closed with 503 and creates no room |
| Chat service | Load through repeated opens | Each open charges the caller's rate-limit bucket before the call |
| Gateway connections | An upstream that never answers | The idle limit cancels the call |
