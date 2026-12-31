## MODIFIED Requirements

### Requirement: One source for the name of a shop

Every screen and notice that names a shop SHALL take the name from `shop`, by the owner id, with one call for a list. WHEN there is no shop or no answer, a screen SHALL show "Shop #" with the first six characters of the owner id and a notice SHALL carry no name, and neither SHALL show the personal name of the seller. A failed look-up SHALL not break a list, a product page, the cart or the checkout. `ListingService` SHALL have no storefront RPC.

#### Scenario: Shop name: The same everywhere
- **WHEN** a seller renames the shop, and a buyer opens the product page, the shop page and the chat with the seller and gets a message from the seller
- **THEN** page, chat and notice show the new name, and none shows the personal name
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop name: The same everywhere`

#### Scenario: Shop name: No answer
- **WHEN** `shop` does not answer while the cart, the checkout and the product page are drawn
- **THEN** each is complete with the label from the owner id
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/shops.test.ts` `answers with labels when the look-up fails`

#### Scenario: Shop name: A notice of a message
- **WHEN** a seller without a shop, a seller with a shop, and a buyer send a message, and `shop` is down for a fourth
- **THEN** the notices carry no name, the shop, the public name of the buyer, and no name
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestASellerIsNamedByTheShop`

#### Scenario: Shop name: In the chat
- **WHEN** a buyer opens a conversation, and the seller answers live
- **THEN** list, header and messages of the seller show the shop, not the name in the message
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `names the seller by the shop`

#### Scenario: Shop name: No storefront RPC
- **WHEN** the descriptor of `ListingService` is read
- **THEN** it has no storefront RPC and no storefront message, and it has the two featured RPCs
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestTheStorefrontContractIsGone`
