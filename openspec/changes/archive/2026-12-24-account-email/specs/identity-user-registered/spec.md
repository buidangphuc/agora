## MODIFIED Requirements

### Requirement: GetMyAccount returns the caller's own account

`AuthService.GetMyAccount` SHALL take no request fields and SHALL return
`{user_id, created_at, email, email_verified, pending_email}` for the calling Principal only. `email` SHALL be the
confirmed address and `pending_email` the address that waits for its confirmation; each is empty when it is not set. An anonymous caller SHALL be refused with `UNAUTHENTICATED`. The gateway SHALL route it for any
signed-in user and SHALL refuse an anonymous call with 401.

#### Scenario: A signed-in user reads their own account

- **WHEN** a buyer who registered 2 hours ago calls `GetMyAccount` through the gateway
- **THEN** the response `user_id` equals that buyer's id and `created_at` is within 5 seconds of the registration time

#### Scenario: An anonymous call is refused

- **WHEN** a caller with no token calls `GetMyAccount` at the gateway, and a caller without a Principal calls it directly on `identity`
- **THEN** the gateway answers 401 and `identity` answers `UNAUTHENTICATED`
- **VERIFIED BY**: `edge/gateway/internal/edge/q7_identity_test.go` `TestQ7GetMyAccountAnonymousIs401`

#### Scenario: A caller can never read another user's account

- **WHEN** buyer B calls `GetMyAccount` with a header or metadata value naming buyer A's id
- **THEN** the response `user_id` is B's own id and nothing of A's account is returned
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/get_my_account_test.go` `TestGetMyAccountIgnoresOtherUserNamedInMetadata`

#### Scenario: A seller and a buyer are both allowed

- **WHEN** a seller and a buyer each call `GetMyAccount` through the gateway
- **THEN** each response carries that caller's own `user_id` and no role or scope beyond a valid token is required
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/get_my_account_test.go` `TestGetMyAccountAllowsSellerAndBuyer`

#### Scenario: A principal whose account no longer exists

- **WHEN** a valid token's subject has no user row and the caller invokes `GetMyAccount`
- **THEN** `identity` answers `NOT_FOUND` and returns no account data
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/get_my_account_test.go` `TestGetMyAccountMissingRowIsNotFound`
