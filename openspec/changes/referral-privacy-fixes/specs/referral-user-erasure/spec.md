## ADDED Requirements

### Requirement: The erasure removes the share links to the shop of the user

The erasure SHALL delete, in its transaction, every `share_links` row of the kind `shop` or `seller` whose target is the erased user, whoever made it. Links to other targets SHALL stay.

#### Scenario: REF-23 A link of another person to the shop of an erased seller ends
- **GIVEN** user W and a visitor each shared the shop of seller U, and W also shared the shop of another seller and a listing
- **WHEN** the `UserErased` of U is applied
- **THEN** the links to the shop of U are not found any more, no share link holds the id of U, and the other two links still resolve
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_erasure_pg_test.go` `TestErasureDeletesTheLinksToTheShopOfTheUser`
