## MODIFIED Requirements

### Requirement: A click on an assistant card is reported with its answer

When a buyer clicks "Xem Ngay" or "Mua Ngay" on a product card of a reply (a second "Mua Ngay" click while a purchase runs is no click), the app SHALL send exactly one `select_item` event for that click, with `itemId` = the card listing, `index` = the 1-based card position, `placementId` and `itemListId` = `assistant.suggestions`, `impressionId` = the reply's `request_id` and `modelVersion` = the reply's `model_version`. An empty `request_id` or `model_version` SHALL be left out. The event SHALL carry no question and no reply text. The `ai_interaction` event of the same click is unchanged.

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

## ADDED Requirements

### Requirement: Mua Ngay on an assistant card buys that card

"Mua Ngay" SHALL put one unit of the listing of the card into the cart and open `/checkout?items=<line id of the answer>`, and SHALL send `add_to_cart` as the product page does. A listing with variants or without stock SHALL open `/listing/<id>` and add nothing. A guest SHALL go to the login with the listing as return address. A refusal SHALL be shown on the card. The line of the answer SHALL be the plain line of the listing, never a line of a combo. A second click while it runs or while the next page loads SHALL do nothing. While it runs only the clicked card SHALL show progress and the other buy buttons SHALL be disabled. After a refusal the buyer SHALL be able to click again.

#### Scenario: Assistant buy now checks out the card only
- **WHEN** a signed-in buyer clicks "Mua Ngay" on a card
- **THEN** the cart gets one unit of that listing and the checkout of that line opens, also when a combo in the cart holds that listing
- **VERIFIED BY**: `apps/buyer/src/features/cart/actions.test.ts` `returns the plain line, not a combo line of the same listing`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `buys one unit of the card and opens the checkout of that line`; `apps/buyer/src/features/assistant/actions.test.ts` `adds one unit and answers the line of the cart`; `e2e/tests/e2e/features/frontend/buyer_stop_harm.feature` `Assistant buy now checks out the card only`

#### Scenario: Assistant buy now with a variant or no stock opens the listing
- **WHEN** the listing has variants or no stock
- **THEN** its page opens and nothing is added
- **VERIFIED BY**: `apps/buyer/src/features/assistant/actions.test.ts` `adds nothing when the listing %s`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `opens the listing when the buyer has to choose there`

#### Scenario: Assistant buy now as a guest goes to the login
- **WHEN** a guest clicks "Mua Ngay"
- **THEN** the login opens with the listing as return address
- **VERIFIED BY**: `apps/buyer/src/features/assistant/actions.test.ts` `tells that the caller is a guest`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `sends a guest to the login and back to the listing`

#### Scenario: Assistant buy now shows a refusal on the card
- **WHEN** the cart refuses or the call throws
- **THEN** the card shows the reason and the page stays
- **VERIFIED BY**: `apps/buyer/src/features/assistant/actions.test.ts` `passes the refusal of the service on`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows the refusal on the card and stays`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows a failure when the call throws`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `can be tried again after a refusal`

#### Scenario: Assistant buy now ignores a second click
- **WHEN** the buyer clicks again while the purchase runs or while the next page loads
- **THEN** no second call and no second event is made
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `ignores a second click while it runs`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `stays locked while the next page loads`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `shows progress on the bought card only`
