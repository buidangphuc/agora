# buyer-ai-surfaces-ui Specification

## Purpose
Defines how the buyer app shows only the grounded assistant answer, drops invented scores and ratings, and passes AI response provenance and flag exposures to analytics.

## Requirements

### Requirement: The assistant page shows the grounded unary answer only

`/assistant` SHALL send each question as exactly one `ShoppingAssistant` call through the gateway and SHALL render its `replyText`, product cards and follow-ups. It SHALL NOT call `ChatService/StreamChat` or `/api/assistant/stream`, and the route handler SHALL NOT exist. A card SHALL show its rating line only when `ratingText` is non-empty. When the call fails the page SHALL show the apology text and no cards.

#### Scenario: One call per question and no stream
- **WHEN** a buyer asks "tai nghe dưới 500k" on `/assistant` and the mock backend answers with 2 cards
- **THEN** the browser makes exactly 1 request to the assistant Server Action, 0 requests to `/api/assistant/stream`, and the bubble text equals the `replyText` of that response
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `asks once and never streams`; `apps/buyer/src/app/sellerRoutes.test.ts` `/api/assistant/stream`; `apps/buyer/src/lib/gateway/ai.test.ts` `shoppingAssistant maps request + response (bigint price → number)`

#### Scenario: The stream route is gone
- **WHEN** a client POSTs `/api/assistant/stream`
- **THEN** the response status is 404
- **VERIFIED BY**: `apps/buyer/src/app/sellerRoutes.test.ts` `has no route in the buyer app`

#### Scenario: A card without a rating shows no rating line
- **WHEN** a reply card has `ratingText` equal to ""
- **THEN** the card renders its title and price and no element with the rating text, no star glyph and no "đánh giá"
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `hides the rating line when empty`

#### Scenario: A rated card shows exactly the returned rating text
- **WHEN** a reply card has `ratingText` equal to "4.5/5 (12 đánh giá)"
- **THEN** the card shows "4.5/5 (12 đánh giá)" verbatim
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows the returned rating text`

#### Scenario: A failed call shows the apology and no cards
- **WHEN** `askAssistantAction` returns `ok = false` with no message
- **THEN** the bubble shows "Xin lỗi, trợ lý AI đang tạm thời không phản hồi. Vui lòng thử lại." and renders 0 cards
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows the apology on failure`

#### Scenario: A reply without cards is shown as text only
- **WHEN** the response has `replyText` "Mình chưa tra cứu được sản phẩm phù hợp" and 0 cards
- **THEN** the bubble shows that text, renders 0 cards and still renders the follow-up chips returned
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `renders a text-only reply`

### Requirement: Assistant cards report impressions with their placement and provenance

Each product card rendered for a reply SHALL be wrapped in `TrackImpression` with `placementId = "assistant.suggestions"`, `impressionId` = the reply's `request_id`, `modelVersion` = the reply's `model_version` and `position` = the 1-based card index. When the reply has no `request_id`, the card SHALL send no `impressionId`.

#### Scenario: Card impressions carry the placement and the request id
- **WHEN** a reply with `request_id` "r1", `model_version` "mock:v1|search-v2" and 2 cards is visible
- **THEN** the queued `impression` beacons number 2, each has `placementId = "assistant.suggestions"`, `impressionId = "r1"`, `modelVersion = "mock:v1|search-v2"`, and positions 1 and 2
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `cards report impressions with provenance`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `cards report impressions with provenance`

#### Scenario: A reply without a request id sends no impression id
- **WHEN** the reply has `request_id` equal to "" and 1 card
- **THEN** the queued impression beacon has no `impressionId` key and no `modelVersion` key
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `omits empty provenance`

#### Scenario: A reply without cards queues no impression
- **WHEN** the reply has 0 cards
- **THEN** 0 `impression` beacons are queued
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports nothing without cards`

### Requirement: AI interaction beacons carry the response provenance in wire fields

`trackAiInteraction` SHALL accept an optional `{ requestId, modelVersion }`. When `requestId` is non-empty the beacon SHALL carry `impressionId = requestId`, and when `modelVersion` is non-empty it SHALL carry `modelVersion`. The beacon `properties` SHALL stay exactly `{surface, action}`. The assistant, the seller chat copilot and the AI review summary SHALL pass the provenance of the response that produced the interaction on every `shown`, `accepted` and `edited` event. The dispatcher SHALL forward the two fields on events with no items.

#### Scenario: The helper puts provenance in wire fields only
- **WHEN** `trackAiInteraction("assistant", "shown", undefined, { requestId: "r1", modelVersion: "mock:v1" })` is called
- **THEN** one beacon is queued with `impressionId = "r1"`, `modelVersion = "mock:v1"` and `properties` equal to `{ surface: "assistant", action: "shown" }`
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/ai.test.ts` `sends provenance in wire fields only`

#### Scenario: Empty provenance sends nothing extra
- **WHEN** `trackAiInteraction("review_summary", "shown", "lst_1", { requestId: "", modelVersion: "" })` is called
- **THEN** the queued beacon has no `impressionId` key and no `modelVersion` key
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/ai.test.ts` `omits empty provenance`

#### Scenario: The assistant accepted click reuses the reply provenance
- **WHEN** the buyer clicks "Xem Ngay" on a card of the reply with `request_id` "r1"
- **THEN** the queued `ai_interaction` has `impressionId = "r1"`, `listingId` = the card listing and `modelVersion` of that reply
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `accepted carries reply provenance`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `accepted carries reply provenance`, `apps/buyer/src/features/assistant/actions.test.ts` `passes the reply provenance through unchanged`

#### Scenario: Copilot events carry the copilot response provenance
- **WHEN** the seller loads suggestions whose response has `request_id` "c1" and then inserts and edits one
- **THEN** the `shown`, `accepted` and `edited` events each carry `impressionId = "c1"`
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `copilot events carry provenance`

#### Scenario: The review summary shown event carries the summary provenance
- **WHEN** a PDP renders the AI summary whose response has `request_id` "s1" and `model_version` "mock:v1"
- **THEN** the single `review_summary` `shown` has `impressionId = "s1"` and `modelVersion = "mock:v1"`
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `shown carries provenance`

#### Scenario: Provenance never enters properties or free text
- **WHEN** a buyer asks a question containing "SECRET-PROMPT-7" and the reply cards are shown and clicked
- **THEN** no captured `/api/track` body contains "SECRET-PROMPT-7" or the reply text, every `ai_interaction` `properties` has exactly the keys `surface` and `action`, and the gateway answers each batch 2xx
- **VERIFIED BY**: `packages/web/analytics/src/ai.test.ts` `sends only surface and action (listing id on the beacon, no other key)`; `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionExtraKeyRejected`; `apps/buyer/src/features/assistant/AssistantChat.privacy.test.tsx` `no beacon carries the prompt or the reply`; `packages/web/analytics/src/wire.contract.test.ts` `every event of the browser has the wire shape that the gateway test posts`; `edge/gateway/internal/edge/collector_contract_test.go` `TestTrackAcceptsEveryBrowserBeaconWithEveryField`

#### Scenario: A viewer without the seller role emits no copilot provenance
- **WHEN** a buyer who is not the thread's seller sends a message in a thread (no copilot role)
- **THEN** 0 `ai_interaction` events with `surface = chat_copilot` are queued
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`

#### Scenario: A tracker failure still leaves the AI action working
- **WHEN** the tracker throws while the assistant renders a reply with provenance
- **THEN** the reply and cards still render and no error is shown
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/ai.test.ts` `swallows tracker failure`

### Requirement: The home page links to the assistant and invents no match

`AssistantBlock` SHALL render a link to `/assistant` and SHALL NOT compute, show or send any match score, canned advice or locally ranked product list. `AiAssistantModal` keyword matching SHALL be deleted.

#### Scenario: The home entry points to the assistant page
- **WHEN** a visitor opens `/`
- **THEN** the assistant entry is a link whose `href` is `/assistant` and activating it loads `/assistant`
- **VERIFIED BY**: `apps/buyer/src/features/home/AssistantBlock.test.tsx` `links to the assistant page`; `apps/buyer/src/features/home/AssistantBlock.test.tsx` `links to the assistant page`

#### Scenario: No invented score is rendered
- **WHEN** the home page renders the assistant entry
- **THEN** the markup contains no "%" match badge and no text matching "Phù hợp \d+%"
- **VERIFIED BY**: `apps/buyer/src/features/home/AssistantBlock.test.tsx` `renders no match score`

#### Scenario: The entry does not load the feed
- **WHEN** the feed loader is unavailable (it throws)
- **THEN** `AssistantBlock` still renders the link
- **VERIFIED BY**: `apps/buyer/src/features/home/AssistantBlock.test.tsx` `does not depend on the feed`

### Requirement: The copilot request names the thread listing and keeps seller-only access

`chatCopilotAction` SHALL pass the active thread's `listingId` to `ChatCopilot` and SHALL return the response `quickReplies`, `requestId` and `modelVersion`. The "Gợi ý AI" control SHALL stay visible only to the thread's seller.

#### Scenario: The listing id reaches the copilot call
- **WHEN** the seller clicks "Gợi ý AI" in a thread about listing `lst_7`
- **THEN** the gateway `chatCopilot` is called once with `listingId = "lst_7"`
- **VERIFIED BY**: `apps/buyer/src/features/chat/actions.test.ts` `passes the thread listing`

#### Scenario: A failed copilot call shows no suggestions
- **WHEN** the gateway `chatCopilot` call fails
- **THEN** the action returns `ok = false`, the previous suggestions stay unchanged and 0 `ai_interaction` events are queued
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `reports nothing for empty or failed copilot`

#### Scenario: A buyer has no copilot
- **WHEN** a buyer who is not the thread's seller (not the owner of the thread) opens the thread
- **THEN** the "Gợi ý AI" button is absent and `chatCopilotAction` is never called
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`; `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`

### Requirement: Flag variants are evaluated on the server and exposure is reported once

`getVariant(flag, entityId)` SHALL be server-only and SHALL evaluate a Flipt string variant flag with the targeting key SHA-256(`FLAG_ENTITY_SALT` + entityId) as lowercase hex, never the raw id. It SHALL return `null` when flags are disabled, `entityId` is empty, the evaluation errors or takes longer than 50 ms. The `ExperimentExposure` client leaf SHALL send one `experiment_exposure` beacon with `properties` exactly `{flag, variant}` per mount, and SHALL send nothing when `variant` is `null` or empty.

#### Scenario: A resolved variant is returned and the id is hashed
- **WHEN** `getVariant("home-feed-ranker", "u-1")` runs and Flipt returns variant "b"
- **THEN** it returns "b" and the targeting key passed to Flipt equals the SHA-256 hex of the salt plus "u-1", with no occurrence of "u-1"
- **VERIFIED BY**: `apps/buyer/src/lib/flags/variant.test.ts` `hashes the entity id`

#### Scenario: A slow or failing Flipt yields no variant
- **WHEN** Flipt takes 80 ms or throws
- **THEN** `getVariant` returns `null` within 60 ms and logs no entity id
- **VERIFIED BY**: `apps/buyer/src/lib/flags/variant.test.ts` `times out to null`

#### Scenario: Disabled flags or an empty entity yield no variant
- **WHEN** `FEATURE_FLAGS_ENABLED` is "false", or `entityId` is ""
- **THEN** `getVariant` returns `null` without calling Flipt
- **VERIFIED BY**: `apps/buyer/src/lib/flags/variant.test.ts` `returns null when disabled or without entity`

#### Scenario: Exposure is sent once per mount with only flag and variant
- **WHEN** `<ExperimentExposure flag="home-feed-ranker" variant="b" />` mounts and the parent re-renders twice
- **THEN** exactly one beacon is queued, with `type = "experiment_exposure"` and `properties` equal to `{ flag: "home-feed-ranker", variant: "b" }`
- **VERIFIED BY**: `apps/buyer/src/features/tracking/ExperimentExposure.test.tsx` `sends one exposure per mount` (unit-only: no page calls `getVariant` while the flags are off, so no browser journey can produce it, AGENTS.md 9b; its FEATURES entry is `not-testable`; storage of type 22 is covered by `analytics-experiment-reports`)

#### Scenario: No variant sends no exposure
- **WHEN** `<ExperimentExposure flag="home-feed-ranker" variant={null} />` mounts
- **THEN** 0 beacons are queued
- **VERIFIED BY**: `apps/buyer/src/features/tracking/ExperimentExposure.test.tsx` `sends nothing without a variant`

#### Scenario: A browser bundle never contains the flag client
- **WHEN** the production client bundle is built
- **THEN** no client chunk imports `@openfeature/server-sdk` or contains the Flipt address
- **VERIFIED BY**: `apps/buyer/src/lib/flags/variant.test.ts` `is server-only`

### Requirement: Buyers with analytics consent can rate an assistant reply

`/assistant` SHALL render a thumbs up and a thumbs down button under each AI reply that has a non-empty `requestId`,
only when the buyer is signed in and the `agora_consent` cookie grants `analytics`. A click SHALL call
`FeedbackService.RecordAssistantFeedback` once with `request_id` equal to the reply's `requestId` (the `impressionId` of
its AI analytics beacons) and `helpful` true for thumbs up and false for thumbs down. The buyer SHALL keep one vote per
reply and MAY change it. A response with `stored` false and status OK SHALL be treated as success. The view SHALL NOT show any error to the buyer when the call fails.

#### Scenario: A consenting signed-in buyer sees the buttons
- **WHEN** a signed-in buyer with `agora_consent` `a=1` receives an assistant reply whose `requestId` is "req-1"
- **THEN** that reply shows exactly 1 thumbs up button and 1 thumbs down button, both enabled and none pressed
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows thumbs to a consenting buyer`

#### Scenario: Thumbs up sends the reply id and helpful true
- **WHEN** a consenting signed-in buyer clicks thumbs up under the reply with `requestId` "req-1"
- **THEN** exactly 1 `RecordAssistantFeedback` call is made with `request_id` "req-1" and `helpful` true, and the thumbs up button is shown as pressed
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `sends helpful true for thumbs up`

#### Scenario: The feedback id equals the beacon impression id
- **WHEN** a consenting buyer clicks thumbs down under a reply whose cards were reported with `impressionId` "req-1"
- **THEN** the `RecordAssistantFeedback` call carries `request_id` "req-1", equal to that `impressionId`, and `helpful` false
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `sends thumbs down with the impression id of the reply cards`

#### Scenario: Changing the vote sends the opposite value once
- **WHEN** a consenting buyer clicked thumbs up under "req-1" and then clicks thumbs down under the same reply
- **THEN** the second call carries `request_id` "req-1" and `helpful` false, the thumbs down button is pressed and the thumbs up button is not, and 2 calls were made in total
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `changes the vote`

#### Scenario: Clicking the selected button again sends nothing
- **WHEN** a consenting buyer clicks the thumbs up button that is already pressed under "req-1"
- **THEN** no further `RecordAssistantFeedback` call is made and the button stays pressed
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `ignores a repeated click`

#### Scenario: Two replies are voted independently
- **WHEN** a consenting buyer clicks thumbs up under "req-1" and thumbs down under "req-2"
- **THEN** the 2 calls carry `request_id` "req-1" with `helpful` true and "req-2" with `helpful` false, and each reply shows only its own pressed button
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `votes replies independently`

#### Scenario: Without analytics consent nothing is rendered or sent
- **WHEN** a signed-in buyer whose `agora_consent` has `a=0` (or has no `agora_consent` cookie) receives an assistant reply with `requestId` "req-1"
- **THEN** the reply shows 0 thumbs buttons and 0 `RecordAssistantFeedback` calls are made
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `hides thumbs without consent`

#### Scenario: Consent withdrawn after render sends nothing
- **WHEN** the buttons are shown, then the buyer sets `agora_consent` to `a=0`, then clicks thumbs up
- **THEN** 0 `RecordAssistantFeedback` calls are made and the buttons are no longer rendered
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `rechecks consent at click`

#### Scenario: A guest sees no buttons
- **WHEN** a visitor without a session opens `/assistant` and receives a reply with `requestId` "req-1" while `agora_consent` has `a=1`
- **THEN** the reply shows 0 thumbs buttons and 0 `RecordAssistantFeedback` calls are made
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `hides thumbs from a guest`

#### Scenario: The Server Action rejects a call without a session
- **WHEN** `recordAssistantFeedbackAction("req-1", true)` runs with no session token
- **THEN** it returns `ok = false` and makes 0 gateway calls
- **VERIFIED BY**: `apps/buyer/src/features/assistant/actions.test.ts` `feedback action rejects without a session`

#### Scenario: A reply without a request id has no buttons
- **WHEN** the welcome message or an apology bubble (empty `requestId`) is rendered for a consenting signed-in buyer
- **THEN** that bubble shows 0 thumbs buttons
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `no thumbs without a request id`

#### Scenario: A response with stored false is treated as success
- **WHEN** a consenting buyer clicks thumbs up and the gateway answers OK with `stored` false (server found no consent)
- **THEN** the Server Action returns `ok = true`, the thumbs up button stays pressed, and the view shows no toast, no alert role and no new text
- **VERIFIED BY**: `apps/buyer/src/features/assistant/actions.test.ts` `stored false counts as success`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `stored false keeps the vote`

#### Scenario: A failed vote is silent and rolls back
- **WHEN** a consenting buyer clicks thumbs up and the Server Action returns `ok = false` (or throws); in e2e the real `eval` container is stopped so the gateway call fails
- **THEN** the view shows no toast, no alert role and no new text, and the thumbs up button returns to its previous state (not pressed)
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `fails silently and rolls back`

#### Scenario: A failed change keeps the earlier vote
- **WHEN** a buyer voted thumbs up under "req-1", then clicks thumbs down and that call fails
- **THEN** the thumbs up button is pressed again, the thumbs down button is not, and nothing is shown to the buyer
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `a failed change keeps the earlier vote`

#### Scenario: A second click while a vote is in flight is ignored
- **WHEN** a buyer clicks thumbs up and, before that call settles, clicks thumbs down under the same reply
- **THEN** only 1 `RecordAssistantFeedback` call is made (the one in flight)
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `ignores clicks while in flight`

#### Scenario: Voting never blocks the chat
- **WHEN** a vote call is pending and the buyer sends a new question
- **THEN** the question is sent as 1 `ShoppingAssistant` call and the chat input stays enabled
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `vote does not block chat`

#### Scenario: The vote reaches eval and is stored as a covert label
- **WHEN** a consenting signed-in buyer clicks thumbs up under a real assistant reply on the local stack
- **THEN** the gateway answers the call with status 200 and `RecordAssistantFeedbackResponse.stored` is true and a label with the reply's `request_id` exists
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `The vote reaches eval and is stored as a covert label`

#### Scenario: An early vote is kept
- **WHEN** a consenting signed-in buyer clicks thumbs up under a real assistant reply right after it renders, before `eval` has snapshotted the reply's trace
- **THEN** the gateway answers status 200 with `stored` true, the thumbs up button stays pressed (no rollback), and after the next snapshot poll a `buyer_thumb` PASS label exists for that reply's trace
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEarlyVoteStoredPendingThenAttached_ER34`; `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`, `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEarlyVoteStoredPendingThenAttached_ER34`

### Requirement: A click on an assistant card is reported with its answer

When a buyer clicks "Xem Ngay" or "Mua Ngay" on a product card of a reply, the app SHALL send exactly one `select_item` event for that click, with `itemId` = the card listing, `index` = the 1-based card position, `placementId` and `itemListId` = `assistant.suggestions`, `impressionId` = the reply's `request_id` and `modelVersion` = the reply's `model_version`. An empty `request_id` or `model_version` SHALL be left out. The event SHALL carry no question and no reply text. The `ai_interaction` event of the same click is unchanged.

#### Scenario: A card click carries the placement, the position and the reply id
- **WHEN** a reply with `request_id` "r1" shows 2 cards and the buyer clicks "Xem Ngay" and then "Mua Ngay" on the second
- **THEN** each click sends one `select_item` with the second listing, position 2, placement `assistant.suggestions`, `impressionId = "r1"` and the model version
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `each click on a card sends one select_item with the placement, position and reply id`

#### Scenario: A card click of a reply without an id carries no reply id
- **WHEN** the reply has an empty `request_id` and the buyer clicks its card
- **THEN** the `select_item` has no `impressionId` and no `modelVersion`
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `a click on a card of a reply without an id carries no reply id`

#### Scenario: A card click sends no question and no answer text
- **WHEN** the buyer asks a question and clicks a card of the reply
- **THEN** one `click` beacon is sent with the listing, the placement and the reply id, and no beacon holds the question or the reply text
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.privacy.test.tsx` `no beacon carries the prompt or the reply`
