## MODIFIED Requirements

### Requirement: Chat notifications name the sender

A chat notification SHALL name the sender: the name of the shop from `shop` when the sender is the
thread's seller, otherwise the user's display name from `identity`. WHEN there is no shop or no
answer for the seller, the title SHALL name "Shop #" with the first six characters of the seller id
and SHALL NOT name the person. WHEN the lookup of a buyer fails or returns nothing, the title SHALL
fall back to a neutral label. The notification SHALL still be created in every case.

#### Scenario: A seller reply names the shop
- **WHEN** a seller whose shop is named "Nhà Sách An Nhiên" replies in a thread
- **THEN** the buyer's chat notification title contains "Nhà Sách An Nhiên"
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestResolve_SellerGetsShopName`, `TestResolverSendsReadOnlyServicePrincipal`; `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_TitleUsesResolvedName`, `TestChat_LookupFailureStillNotifies`

#### Scenario: Name lookup failure still notifies

- **WHEN** the name lookup fails
- **THEN** the chat notification is created with "Shop #" and the id for a seller and with the neutral label for a buyer
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestResolve_LookupFailureYieldsNoPersonalName`; `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_LookupFailureStillNotifies`
