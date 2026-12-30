## MODIFIED Requirements

### Requirement: Admin lists and finds users

`AccountAdminService.ListUsers` SHALL, for a caller holding scope `admin`, return users ordered by creation time, newest first, filtered by `status` when given and by `query` as an exact user id, an exact phone number in any spelling, an exact confirmed email address, or a display name prefix without case. Each row SHALL carry the display name and a masked login: the last three digits of the phone number, or the first character and the domain of the address. It SHALL NOT carry the full number or address. It SHALL page with `common.v1.PageRequest` (default 20, maximum 100, larger values clamped) and SHALL NOT return the password hash. It SHALL NOT write an audit event.

#### Scenario: User enforcement: Find by username prefix
- **WHEN** an admin lists with query `nguyen` and users with the display names `Nguyen A`, `Nguyen B` and `Tran C` exist, and then with the phone number of `Tran C` in another spelling
- **THEN** the response holds exactly `Nguyen B` and `Nguyen A`, the newer first, and then exactly `Tran C`
- **VERIFIED BY**: `identity` `internal/store` `TestListUsersPrefix`

#### Scenario: User enforcement: Find by exact id
- **WHEN** an admin lists with query equal to a user's id
- **THEN** the response holds exactly that user
- **VERIFIED BY**: `identity` `internal/store` `TestListUsersExactID`

#### Scenario: User enforcement: Filter by status
- **WHEN** an admin lists with status `SUSPENDED` and 2 of 10 users are suspended
- **THEN** the response holds exactly those 2 users with `status_reason` and `status_until` set
- **VERIFIED BY**: `identity` `internal/store` `TestListUsersStatusFilter`

#### Scenario: User enforcement: Wildcards in the query are literal
- **WHEN** an admin lists with query `%` or `_` or `a\`
- **THEN** no user whose display name does not start with that literal text is returned and the call does not fail
- **VERIFIED BY**: `identity` `internal/store` `TestListUsersEscapesLikeWildcards`

#### Scenario: User enforcement: Paging boundaries
- **WHEN** 101 users exist and an admin lists with `page_size` 100, then with the returned cursor, and a third time with `page_size` 500
- **THEN** the first page holds 100 users and a non-empty `next_cursor`, the second holds 1 user and an empty `next_cursor`, and the third call is clamped to 100 users
- **VERIFIED BY**: `identity` `internal/store` `TestListUsersPaging`

#### Scenario: User enforcement: Oversized query is rejected
- **WHEN** an admin lists with a query of 65 bytes
- **THEN** the call returns `InvalidArgument`
- **VERIFIED BY**: `identity` `internal/rpc` `TestListUsersQueryTooLong`

#### Scenario: User enforcement: Listing never exposes credentials and is not audited
- **WHEN** an admin lists users
- **THEN** the serialized response contains no password hash, no full phone number and no full address and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/rpc` `TestListUsersNoCredentialsNoAudit`

#### Scenario: User enforcement: Non-admin cannot list users
- **WHEN** a seller, and in a second case an anonymous caller, calls ListUsers
- **THEN** the first call returns `PermissionDenied` and the second returns `Unauthenticated`
- **VERIFIED BY**: `identity` `internal/rpc` `TestListUsersRequiresAdminScope`
