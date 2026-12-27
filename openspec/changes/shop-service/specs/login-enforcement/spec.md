## ADDED Requirements

### Requirement: Restricted users lose the rights to sell

Access tokens issued by `Login` or `RefreshSession` for a user with status `restricted` SHALL carry the scopes of the user's roles minus `listing.write` and `shop.write`. Every other scope of the roles SHALL be kept. Tokens for `active` users SHALL be unchanged. An `admin` user is never restricted.

#### Scenario: Login enforcement: Restricted seller token lacks listing.write
- **WHEN** a restricted seller logs in
- **THEN** the access token scopes equal the seller scopes without `listing.write` and `shop.write` and still contain `listing.read`, `engagement:write` and `search:write`
- **VERIFIED BY**: `identity` `internal/authz` `TestScopesForUserRestricted` and `identity` `internal/identity` `TestLoginRestrictedSellerNoListingWrite`

#### Scenario: Login enforcement: Active user scopes unchanged
- **WHEN** an active seller and an active admin log in
- **THEN** their scopes equal `ScopesForRoles` of their roles
- **VERIFIED BY**: `identity` `internal/authz` `TestScopesForUserActiveUnchanged`

#### Scenario: Login enforcement: Reinstated user regains listing.write at next refresh
- **WHEN** a restricted seller is set to `active` and then presents a valid refresh token
- **THEN** the new access token contains `listing.write`
- **VERIFIED BY**: `identity` `internal/identity` `TestRefreshAfterReinstatementRestoresScope`

#### Scenario: Login enforcement: Unknown status gets no extra scopes
- **WHEN** `ScopesForUser` is called with an unrecognised status string
- **THEN** it returns the scopes of the roles minus `listing.write` (fail closed)
- **VERIFIED BY**: `identity` `internal/authz` `TestScopesForUserUnknownStatusFailsClosed`

## REMOVED Requirements

### Requirement: Restricted users lose listing.write only

**Reason**: A restricted seller must not change the shop either.
**Migration**: Requirement "Restricted users lose the rights to sell".
