## Why

The shopping assistant has no signal from the buyers who read its replies. The llm-eval-platform initiative collects human
labels in three modes; the covert mode (b) is a thumbs up/down under an assistant reply. This slice adds the buyer-facing
control in team-frontend. team-eval stores the vote as a label with mode `covert` and source `buyer_thumb`, joined to the
trace by the reply's `request_id`. team-eval also re-checks analytics consent on the server, so the frontend gate is a
courtesy and not the security boundary.

initiative: llm-eval-platform

## What Changes

- `team-frontend/src/features/assistant/AssistantChatView.tsx`: under each AI bubble that carries a non-empty `requestId`,
  render a thumbs up and a thumbs down button. They render only when the buyer is signed in and the `agora_consent`
  cookie has `analytics` granted.
- One vote per reply, changeable. A click calls the new Server Action `recordAssistantFeedbackAction(requestId, helpful)`,
  which calls `FeedbackService.RecordAssistantFeedback { request_id, helpful }` through the gateway with the session token.
  The `request_id` is the one already used as `impressionId` in the AI analytics beacons. No new id is minted.
- `team-frontend/src/lib/gateway/` gets a feedback wrapper and client (`feedback` next to `ai`), with view types, no proto
  types in components (same pattern as `shoppingAssistant`).
- `/assistant` page passes `signedIn` (server-side session check) to the view. The view reads consent with the existing
  `readConsent()`.
- The response is `RecordAssistantFeedbackResponse { stored }`. `stored=false` with status OK means team-eval found no analytics
  consent for the buyer; the UI treats it exactly like success: no error, the selection stays. Only a gRPC error or timeout is a failure.
- A failed call (error or timeout) is silent: no toast, no error text. The buyer's selection rolls back to its previous state.
- No new analytics beacon, no free text, no storage of the vote in the browser.

## Depends on

- `eval-gateway-routes` (route and `ai:use` scope gate for `FeedbackService`), which depends on `eval-contract`
  (`platform/eval/v1/eval.proto`).
- `FeedbackService.RecordAssistantFeedback` is NOT in `platform-core/packages/proto` yet; the slice cannot compile
  its client until `eval-contract` lands and the generated client is synced into `team-frontend/src/generated`.

## NFR

- Rendering the buttons adds no network request and no extra render pass on the reply path; the assistant reply latency is
  unchanged.
- A vote is one gateway call; the click handler updates the UI optimistically and never blocks the chat input.
- The Server Action times out with the gateway client default; a timeout counts as a failure (silent, rollback).
- Availability: a team-eval outage must not affect chatting; the buttons simply fail silently.
- Limit: at most one in-flight vote per reply; further clicks on that reply are ignored until it settles.

## Data classification

| field | where | purpose | consent basis | retention |
|---|---|---|---|---|
| `request_id` (reply id, opaque) | request to gateway | joins the vote to the assistant trace | analytics consent (`agora_consent` `a=1`), re-checked by team-eval | label retention follows the trace (`EVAL_REAL_LABEL_RETENTION_DAYS`, default 90 locally, prod value is a DPO decision) |
| `helpful` (bool) | request to gateway | covert pass/fail label on the reply | analytics consent, re-checked by team-eval | same as above |
| buyer identity | session token, forwarded by the gateway; never in the body | attributes the vote for one-vote-per-reply and erasure | analytics consent | deleted on `identity.events/UserErased` (team-eval) |

The frontend stores nothing: the selected state lives in component memory only and is lost on reload.

## Threat model

- Assets: buyer consent, the integrity of the label set, the link between a buyer and a reply.
- Abuse: (1) a client forges the request without consent, mitigated by the server consent re-check (team-eval, out of
  this slice) and the `ai:use` gate at the gateway; (2) vote stuffing on another buyer's reply, mitigated server-side by
  keying the vote on (user, request_id) (team-eval, out of this slice); (3) the frontend leaks a vote when consent is
  withdrawn, mitigated by reading consent at render and again at click time.
- The `stored` flag is never shown or logged by the frontend, so a buyer cannot probe the server consent state through the UI.
- Authz rule: only a signed-in buyer with analytics consent sees the buttons and sends a vote. A guest never sees them
  and the Server Action rejects a call without a session token before any gateway call.
- No personal data is logged: the Server Action logs neither the request id nor the user id.

## Open assumptions

- Interface source: `plans/llm-eval-platform/interfaces.md` (`RecordAssistantFeedbackRequest { request_id, helpful }` returns `RecordAssistantFeedbackResponse { stored }`; scope `ai:use`).
- E2E fault mode for the silent-failure scenario: the scenario stops the real `team-eval` container and the teardown starts it again (same pattern as other destructive e2e scenarios). No route mocking or fake service, per the mock-data-not-mock-services rule.
- A reply without `requestId` (welcome message, apology) gets no buttons: there is nothing to join the vote to.
- Clicking the already-selected button does nothing (no retract RPC exists in the contract).
