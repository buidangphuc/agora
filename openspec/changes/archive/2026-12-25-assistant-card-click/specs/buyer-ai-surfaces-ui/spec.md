## ADDED Requirements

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
