## MODIFIED Requirements

### Requirement: AccountAdminService.CreateLabeler is routed and gated on admin at the edge

`gateway` SHALL route `AccountAdminService/CreateLabeler` to identity through a forwarder in the existing AccountAdmin forwarding file and SHALL require the scope `admin` before forwarding, the same gate as the other admin-only AccountAdmin RPCs. The gateway SHALL forward the resolved principal as trusted metadata exactly as for the other routes and SHALL NOT forward a principal supplied by the client. The response fields `user_id` and `one_time_password` SHALL pass through unchanged. The gateway SHALL NOT log the request or response body, and in particular SHALL NOT log `one_time_password`. An anonymous caller SHALL receive `unauthenticated` (HTTP 401); a verified caller without `admin`, including buyer, seller and labeler, SHALL receive `permission_denied` (HTTP 403) and identity SHALL receive no call. When identity is stopped the gateway SHALL answer `unavailable` (HTTP 503) without host, port or dial text.

#### Scenario: An admin creates a labeler through the gateway
- **WHEN** the seeded admin calls `CreateLabeler` with identifier `labeler.one@example.com` through the gateway
- **THEN** the gateway answers HTTP 200, the body carries the `user_id` and `one_time_password` returned by identity unchanged, and identity received the admin's principal id and the scope `admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerForwardsPrincipalAndPassesResponse`

#### Scenario: The gateway never logs the one-time password
- **WHEN** the seeded admin calls `CreateLabeler` through the gateway and identity returns a known one-time password
- **THEN** the gateway's captured log output contains neither that password nor the request or response body
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerDoesNotLogOneTimePassword`

#### Scenario: Buyer, seller and labeler tokens are refused
- **WHEN** a logged-in buyer, a logged-in seller and a logged-in labeler each call `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 403 to all three calls and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerNeedsAdminScope`

#### Scenario: An anonymous caller is refused
- **WHEN** a request without a token calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 401 and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerAnonymousUnauthenticated`

#### Scenario: A client-supplied principal header is ignored
- **WHEN** a buyer calls `CreateLabeler` with the headers `x-principal-scopes: admin` and `x-principal-id: admin-1`
- **THEN** the gateway answers HTTP 403 and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerIgnoresClientPrincipalHeaders`

#### Scenario: Identity is down
- **WHEN** identity is stopped and the seeded admin calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` and the body contains no host, port or dial text
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerUpstreamDownUnavailable`

#### Scenario: The policy entry is pinned
- **WHEN** the `adminProcedures` entry for `AccountAdminService/CreateLabeler` is read
- **THEN** its required scope is exactly `admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresSetPinned`
