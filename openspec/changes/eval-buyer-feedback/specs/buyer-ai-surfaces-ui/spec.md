## ADDED Requirements

### Requirement: Buyers with analytics consent can rate an assistant reply

`/assistant` SHALL render a thumbs up and a thumbs down button under each AI reply that has a non-empty `requestId`,
only when the buyer is signed in and the `agora_consent` cookie grants `analytics`. A click SHALL call
`FeedbackService.RecordAssistantFeedback` once with `request_id` equal to the reply's `requestId` (the `impressionId` of
its AI analytics beacons) and `helpful` true for thumbs up and false for thumbs down. The buyer SHALL keep one vote per
reply and MAY change it. A response with `stored` false and status OK SHALL be treated as success. The view SHALL NOT show any error to the buyer when the call fails.

#### Scenario: A consenting signed-in buyer sees the buttons
- **WHEN** a signed-in buyer with `agora_consent` `a=1` receives an assistant reply whose `requestId` is "req-1"
- **THEN** that reply shows exactly 1 thumbs up button and 1 thumbs down button, both enabled and none pressed
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `shows thumbs to a consenting buyer`; `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `A consenting signed-in buyer sees the buttons`

#### Scenario: Thumbs up sends the reply id and helpful true
- **WHEN** a consenting signed-in buyer clicks thumbs up under the reply with `requestId` "req-1"
- **THEN** exactly 1 `RecordAssistantFeedback` call is made with `request_id` "req-1" and `helpful` true, and the thumbs up button is shown as pressed
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `sends helpful true for thumbs up`; `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `Thumbs up sends the reply id and helpful true`

#### Scenario: The feedback id equals the beacon impression id
- **WHEN** a consenting buyer clicks thumbs down under a reply whose cards were reported with `impressionId` "req-1"
- **THEN** the `RecordAssistantFeedback` call carries `request_id` "req-1", equal to that `impressionId`, and `helpful` false
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `The feedback id equals the beacon impression id`

#### Scenario: Changing the vote sends the opposite value once
- **WHEN** a consenting buyer clicked thumbs up under "req-1" and then clicks thumbs down under the same reply
- **THEN** the second call carries `request_id` "req-1" and `helpful` false, the thumbs down button is pressed and the thumbs up button is not, and 2 calls were made in total
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `changes the vote`

#### Scenario: Clicking the selected button again sends nothing
- **WHEN** a consenting buyer clicks the thumbs up button that is already pressed under "req-1"
- **THEN** no further `RecordAssistantFeedback` call is made and the button stays pressed
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `ignores a repeated click`

#### Scenario: Two replies are voted independently
- **WHEN** a consenting buyer clicks thumbs up under "req-1" and thumbs down under "req-2"
- **THEN** the 2 calls carry `request_id` "req-1" with `helpful` true and "req-2" with `helpful` false, and each reply shows only its own pressed button
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `votes replies independently`

#### Scenario: Without analytics consent nothing is rendered or sent
- **WHEN** a signed-in buyer whose `agora_consent` has `a=0` (or has no `agora_consent` cookie) receives an assistant reply with `requestId` "req-1"
- **THEN** the reply shows 0 thumbs buttons and 0 `RecordAssistantFeedback` calls are made
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `hides thumbs without consent`; `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `Without analytics consent nothing is rendered or sent`

#### Scenario: Consent withdrawn after render sends nothing
- **WHEN** the buttons are shown, then the buyer sets `agora_consent` to `a=0`, then clicks thumbs up
- **THEN** 0 `RecordAssistantFeedback` calls are made and the buttons are no longer rendered
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `rechecks consent at click`

#### Scenario: A guest sees no buttons
- **WHEN** a visitor without a session opens `/assistant` and receives a reply with `requestId` "req-1" while `agora_consent` has `a=1`
- **THEN** the reply shows 0 thumbs buttons and 0 `RecordAssistantFeedback` calls are made
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `hides thumbs from a guest`

#### Scenario: The Server Action rejects a call without a session
- **WHEN** `recordAssistantFeedbackAction("req-1", true)` runs with no session token
- **THEN** it returns `ok = false` and makes 0 gateway calls
- **VERIFIED BY**: `team-frontend/src/features/assistant/actions.test.ts` `feedback action rejects without a session`

#### Scenario: A reply without a request id has no buttons
- **WHEN** the welcome message or an apology bubble (empty `requestId`) is rendered for a consenting signed-in buyer
- **THEN** that bubble shows 0 thumbs buttons
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `no thumbs without a request id`

#### Scenario: A response with stored false is treated as success
- **WHEN** a consenting buyer clicks thumbs up and the gateway answers OK with `stored` false (server found no consent)
- **THEN** the Server Action returns `ok = true`, the thumbs up button stays pressed, and the view shows no toast, no alert role and no new text
- **VERIFIED BY**: `team-frontend/src/features/assistant/actions.test.ts` `stored false counts as success`; `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `stored false keeps the vote`

#### Scenario: A failed vote is silent and rolls back
- **WHEN** a consenting buyer clicks thumbs up and the Server Action returns `ok = false` (or throws); in e2e the real team-eval container is stopped so the gateway call fails
- **THEN** the view shows no toast, no alert role and no new text, and the thumbs up button returns to its previous state (not pressed)
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `fails silently and rolls back`; `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `A failed vote is silent`

#### Scenario: A failed change keeps the earlier vote
- **WHEN** a buyer voted thumbs up under "req-1", then clicks thumbs down and that call fails
- **THEN** the thumbs up button is pressed again, the thumbs down button is not, and nothing is shown to the buyer
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `a failed change keeps the earlier vote`

#### Scenario: A second click while a vote is in flight is ignored
- **WHEN** a buyer clicks thumbs up and, before that call settles, clicks thumbs down under the same reply
- **THEN** only 1 `RecordAssistantFeedback` call is made (the one in flight)
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `ignores clicks while in flight`

#### Scenario: Voting never blocks the chat
- **WHEN** a vote call is pending and the buyer sends a new question
- **THEN** the question is sent as 1 `ShoppingAssistant` call and the chat input stays enabled
- **VERIFIED BY**: `team-frontend/src/features/assistant/AssistantChatView.test.tsx` `vote does not block chat`

#### Scenario: The vote reaches team-eval and is stored as a covert label
- **WHEN** a consenting signed-in buyer clicks thumbs up under a real assistant reply on the local stack
- **THEN** the gateway answers the call with status 200 and `RecordAssistantFeedbackResponse.stored` is true and a label with the reply's `request_id` exists
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `The vote reaches team-eval and is stored as a covert label`

#### Scenario: An early vote is kept
- **WHEN** a consenting signed-in buyer clicks thumbs up under a real assistant reply right after it renders, before team-eval has snapshotted the reply's trace
- **THEN** the gateway answers status 200 with `stored` true, the thumbs up button stays pressed (no rollback), and after the next snapshot poll a `buyer_thumb` PASS label exists for that reply's trace
- **VERIFIED BY**: `team-eval/internal/rpc/feedback_test.go` `TestEarlyVoteStoredPendingThenAttached_ER34`; `platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature` `An early vote is kept`
