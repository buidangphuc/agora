## MODIFIED Requirements

### Requirement: The shopping assistant reports shown and accepted per grounded reply

`AssistantChatView` SHALL emit `ai_interaction {surface=assistant, action=shown}` once for each AI message that renders at least one product card, and `{surface=assistant, action=accepted}` with `listingId` = the card's listing on each click of that card's "Xem Ngay" link or "Mua Ngay" button. Each event SHALL carry the `request_id` and `model_version` of the reply that holds the card. It SHALL NOT emit for the greeting or for a reply without cards. No `edited` or `dismissed` event exists on this surface.

#### Scenario: A reply with product cards reports shown once
- **WHEN** the assistant reply renders with 2 product cards and the component then re-renders (the visitor types in the input box)
- **THEN** exactly one `ai_interaction` with `surface=assistant`, `action=shown` is queued for that reply, and none for the greeting
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports shown once per reply with cards`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports shown once per reply with cards`

#### Scenario: A reply without cards reports nothing
- **WHEN** the assistant answers with text only (zero product cards) or the unary call fails
- **THEN** zero `ai_interaction` events are queued
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports nothing without cards` (unit-only: cannot be produced with mock ai or without a browser, AGENTS.md 9b; its FEATURES entry is `not-testable`)

#### Scenario: Clicking a product card reports accepted with the listing
- **WHEN** the visitor clicks "Xem Ngay" or "Mua Ngay" on the card for listing `lst_9` (one click each, separately)
- **THEN** each click queues exactly one `ai_interaction` with `surface=assistant`, `action=accepted`, `listingId=lst_9`, and the navigation (`/listing/lst_9`) or the purchase proceeds
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports accepted with the card listing`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports accepted with the card listing`

#### Scenario: Two replies report two shown events
- **WHEN** the visitor gets a second reply that also has cards
- **THEN** exactly two `shown` events exist for the conversation, one per reply, and the first reply is not re-reported
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports shown once per reply with cards`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `reports shown once per reply with cards`
