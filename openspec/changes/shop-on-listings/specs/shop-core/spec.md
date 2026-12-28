## ADDED Requirements

### Requirement: All shops can be announced again

The command `shop resend` SHALL write one `ShopChanged` with the present values and a new event id for every shop, in the order of the shop id, in batches, through the outbox. It SHALL change no shop and no version. It SHALL print the number of shops.

#### Scenario: Resend: An empty copy is filled
- **WHEN** 250 shops were announced before and the command runs twice
- **THEN** each run writes 250 new outbox rows, and versions and times of change are unchanged
- **VERIFIED BY**: `contexts/shop/shop/internal/store/resend_pg_test.go` `TestEveryShopIsAnnouncedAgain`

#### Scenario: Resend: A shop that changes meanwhile
- **WHEN** a shop is changed while the command runs
- **THEN** the last event of the shop on the topic carries its newest version
- **VERIFIED BY**: `contexts/shop/shop/internal/store/resend_pg_test.go` `TestAChangeDuringTheResendWins`

#### Scenario: Resend: Unknown command
- **WHEN** the program is started with an unknown command
- **THEN** it ends with an error and serves nothing
- **VERIFIED BY**: `contexts/shop/shop/internal/app/resend_test.go` `TestAnUnknownCommandIsRefused`
