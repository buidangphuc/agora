## REMOVED Requirements

### Requirement: The phone bar says why it cannot buy and stays uncovered

**Reason**: the chat bubble is drawn again, above the bar, since the bar publishes its height.

**Migration**: "The phone bar says why it cannot buy and the bubble stands above it" replaces it.

## ADDED Requirements

### Requirement: The phone bar says why it cannot buy and the bubble stands above it

Below `lg` the bar of the cart SHALL show above its buy button each notice that the summary card shows: checkout is off, nothing is chosen ("Hãy chọn sản phẩm để mua"), and that the discount is worked out at checkout. The end of the page SHALL stay clear of the taller bar. The chat bubble SHALL stand above the bar, by the measured height of the bar, and never over it.

#### Scenario: The phone cart says that checkout is off
- **WHEN** checkout is off
- **THEN** the bar and the card both say so
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartSelection.test.tsx` `says that checkout is off, above the disabled button`

#### Scenario: A phone cart with nothing chosen says why and keeps the chat above its bar
- **WHEN** every line is unticked on a phone
- **THEN** the bar says to choose a product above the disabled button
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartSelection.test.tsx` `asks for a product when nothing is chosen`; `e2e/tests/e2e/features/frontend/buyer_stop_harm.feature` `A phone cart with nothing chosen says why and keeps the chat above its bar`

#### Scenario: The phone cart says that the discount comes at checkout
- **WHEN** a voucher is applied and only some lines are chosen
- **THEN** the bar says that the discount is worked out at checkout
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartSelection.test.tsx` `says that the discount is worked out at checkout`

#### Scenario: The end of the page stays clear of the taller cart bar
- **WHEN** the bar has a notice
- **THEN** the page is padded below `lg` by the height of the bar
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `keeps the end of the page clear of the taller bar below lg`

#### Scenario: The chat bubble stands above the bottom bar
- **WHEN** a page below `lg` has the bar
- **THEN** the bubble stands above it and does not cover it
- **VERIFIED BY**: `apps/buyer/src/components/ui/FloatingChatBubble.test.tsx` `sits above whatever bottom bar the page has, by its measured height`; `e2e/tests/e2e/features/frontend/buyer_stop_harm.feature` `A phone cart with nothing chosen says why and keeps the chat above its bar`
