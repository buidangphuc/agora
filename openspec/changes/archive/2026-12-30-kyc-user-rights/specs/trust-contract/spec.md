## MODIFIED Requirements

### Requirement: AccountAdminService and UserStatusChanged

`platform/identity/v1/identity.proto` SHALL gain `service AccountAdminService { ListUsers; SetUserStatus }`, `enum UserStatus { UNSPECIFIED=0, ACTIVE=1, RESTRICTED=2, SUSPENDED=3, BANNED=4 }`, `AdminUser { id=1, roles=3, status=4, status_reason=5, status_until=6, created_at=7, display_name=8, login_hint=9 }` with `username=2` reserved, `ListUsersRequest { query=1, status=2, page=3 }`, `ListUsersResponse { users=1, page=2 }`, `SetUserStatusRequest { user_id=1, status=2, reason_code=3, note=4, until=5 }`, `SetUserStatusResponse { user=1, sessions_revoked=2 }` and `UserStatusChanged { user_id=1, status=2, previous_status=3, reason_code=4, until=5, changed_at=6 }`. Comments SHALL document: `ListUsers` needs a user with the staff permission `user.view` and `SetUserStatus` one with `user.set_status` (UNAUTHENTICATED, PERMISSION_DENIED), both edge-routed; `ListUsers` `query` is an exact id, phone number or confirmed email address, or a display name prefix, UNSPECIFIED status means all, and it is a read, not audited; `SetUserStatus` writes audit action `user.set_status` first and returns `UNAVAILABLE` with no change when the sink is down; `FAILED_PRECONDITION` for the caller's own id or an admin target; `INVALID_ARGUMENT` for status UNSPECIFIED, an empty or non-lower_snake_case or over-64-char `reason_code`, a `note` over 500 characters, `until` missing or not in the future for SUSPENDED, or `until` set for any other status; `NOT_FOUND` for an unknown user; every successful call emits one `UserStatusChanged`; a call setting RESTRICTED, SUSPENDED or BANNED (including re-setting the current status) revokes every session of the user and emits one `SessionRevoked` per session, while a call setting ACTIVE revokes none. `UserStatusChanged` SHALL be documented as published on `identity.events`, key = user id, envelope type `platform.identity.v1.UserStatusChanged`. The comments on `AuthService.Login` and `RefreshSession` SHALL state that a SUSPENDED or BANNED user gets `PERMISSION_DENIED` with one generic message that does not tell suspended from banned and does not reveal an end time; the `Login` comment SHALL state that a SUSPENDED user whose `until` has passed is lifted to ACTIVE at that login (`RefreshSession` never lifts); existing messages SHALL NOT change.

#### Scenario: Trust contract: AccountAdminService exists
- **WHEN** the compiled identity descriptor is inspected
- **THEN** `AccountAdminService` has exactly `ListUsers` and `SetUserStatus` with the types above, and the existing services keep their RPCs
- **VERIFIED BY**: Go descriptor test `contracts/platform/identity/v1/userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: User status messages have fixed numbers
- **WHEN** the descriptor test reads `AdminUser`, the four request and response messages, `UserStatusChanged` and `UserStatus`
- **THEN** every field name, number and type and the enum numbers 0 to 4 equal the lists above and no other field exists
- **VERIFIED BY**: Go descriptor test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: UserStatusChanged round-trips
- **WHEN** a `UserStatusChanged` with status SUSPENDED, previous ACTIVE, `reason_code=counterfeit_seller`, `until` and `changed_at` set is serialised and parsed, and a `SetUserStatusRequest` for BANNED with no `until` likewise
- **THEN** every field parses back equal and the unset `until` stays unset
- **VERIFIED BY**: Go round-trip test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Old readers tolerate unknown user status
- **WHEN** bytes of an `AdminUser` with status 4 are parsed with a schema that knows only statuses 0 to 2
- **THEN** parsing succeeds and status 4 is kept as an unknown enum number
- **VERIFIED BY**: Go test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: SetUserStatus authz, audit and errors are documented
- **WHEN** a reader opens the `SetUserStatus` comment
- **THEN** it states the staff permission `user.set_status`, audit `user.set_status` first with `UNAVAILABLE` and no change when the sink is down, FAILED_PRECONDITION for self or an admin target, INVALID_ARGUMENT for each case listed above, NOT_FOUND, one `UserStatusChanged` per call, and session revocation for RESTRICTED, SUSPENDED or BANNED (also when re-set) but none for ACTIVE
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: ListUsers is documented as a read
- **WHEN** a reader opens the `ListUsers` comment
- **THEN** it states the staff permission `user.view`, `query` as an exact id, phone number or confirmed email address, or a display name prefix, and that it is not audited
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Event and login refusal are documented
- **WHEN** a reader opens the `UserStatusChanged` comment and the `Login` and `RefreshSession` comments
- **THEN** the event comment names topic `identity.events`, key = user id and the envelope type, and both auth comments state PERMISSION_DENIED with one generic message for a SUSPENDED or BANNED user, and the `Login` comment states that an expired suspension is lifted at that login
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Non-admin callers are denied user administration
- **WHEN** a reader opens the `AccountAdminService` comment
- **THEN** it states which of `user.view`, `user.set_status` and the scope `admin` each RPC needs, that a caller without it gets PERMISSION_DENIED and a caller without a principal gets UNAUTHENTICATED
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)
