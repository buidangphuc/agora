# user-enforcement Specification

## Purpose
`identity` stores a user enforcement status that admins set audit first, publishing SessionRevoked and UserStatusChanged on change.

## Requirements

### Requirement: Users carry an enforcement status

`identity` SHALL store on each user a `status` (`active`, `restricted`, `suspended`, `banned`), a `status_reason` (reason code), an optional `status_until` and `status_changed_at`. A user created by `Register` or by seeding SHALL be `active`; a row written without a status SHALL read as `active`.

#### Scenario: User enforcement: New user is active
- **WHEN** a buyer registers
- **THEN** the stored user has status `active`, empty `status_reason` and no `status_until`
- **VERIFIED BY**: `identity` `internal/store` `TestCreateUserDefaultsToActive`

#### Scenario: User enforcement: A row written without a status reads as active
- **WHEN** a user row is inserted directly without a status
- **THEN** it has status `active`, no reason and no end time
- **VERIFIED BY**: `identity` `internal/store` `TestUserStatusDefaultsToActive`

#### Scenario: User enforcement: Unknown status value is refused by the schema
- **WHEN** an insert or update sets `users.status` to `frozen`
- **THEN** the database rejects it with a check-constraint violation and the row is unchanged
- **VERIFIED BY**: `identity` `internal/store` `TestUserStatusCheckConstraint`

### Requirement: Admin sets a user's status, audit first

`AccountAdminService.SetUserStatus` SHALL, for a principal of type user holding the staff permission `user.set_status`, and for no caller with the scope `admin` alone, validate the request, load the target user, write one `audit` event, and then in one database transaction update the user's status, revoke every active session of the user (for target status `restricted`, `suspended` or `banned`) and enqueue the outbox events. The audit event SHALL have `actor_id` equal to the caller's verified principal id, `action` `user.set_status`, `target_type` `user`, `target_id` the user id and metadata `status`, `reason_code`, `note` (when given) and `until` (RFC 3339 UTC, when given). The event SHALL be written, through the SDK audit gate, as service principal `service-identity` holding `audit.write`. `UPSTREAM_AUDIT_ADDR` is required in every ENV (no fallback mode). When the write fails or times out, `SetUserStatus` SHALL return `Unavailable` with the message `audit trail unavailable` and SHALL change nothing. The response SHALL carry the updated `AdminUser` and `sessions_revoked`. The request SHALL name the reason in `reason`; an unset or unknown value, `EMPLOYMENT_ENDED` and `EMPLOYMENT_RESTORED` are refused and the text `reason_code` of the request is not read. The stored and audited text is the value name in lower case without its prefix. `AdminUser.status_change_reason` and `UserStatusChanged.reason` SHALL carry the value; both are unspecified for `suspension_expired`. Re-setting the same `restricted`, `suspended` or `banned` status SHALL revoke every active session again. Setting `active` SHALL revoke no session, SHALL store the new `reason_code` in `status_reason` and SHALL clear `status_until`.

#### Scenario: User enforcement: Ban writes one audit event and revokes sessions
- **WHEN** an admin bans a buyer who has 3 active sessions with reason code `scam`
- **THEN** the RPC succeeds with `sessions_revoked` = 3, the user has status `banned` and `status_reason` `scam`, and `audit` holds exactly 1 event with the admin id as `actor_id`, `action` `user.set_status`, `target_type` `user`, the user id as `target_id` and metadata `status` = `banned`
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusBanAuditsAndRevokes`

#### Scenario: User enforcement: Audit is written before the change
- **WHEN** an admin calls SetUserStatus and the audit write is recorded by a fake writer
- **THEN** the fake receives the audit call before the repository transaction is invoked and the event carries the target id from the stored user and the actor id from the principal, not from the request
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusAuditPrecedesChange`

#### Scenario: User enforcement: Audit down refuses the change
- **WHEN** `audit` returns an error, and in a second case a deadline-exceeded, while an admin suspends a user
- **THEN** each case returns `Unavailable` with the message `audit trail unavailable`, the user row and all sessions are unchanged, and no outbox row is written
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusAuditDownReturnsUnavailable`

#### Scenario: User enforcement: No audit upstream configured
- **WHEN** `Load` runs with `ENV=local`, and again with `ENV=production`, each with `UPSTREAM_AUDIT_ADDR` unset
- **THEN** both calls return an error naming `UPSTREAM_AUDIT_ADDR`, so no service without an audit writer ever serves `SetUserStatus`
- **VERIFIED BY**: `identity` `internal/config` `TestAuditAddrRequiredInEveryEnv`

#### Scenario: User enforcement: Audit is called as the service principal
- **WHEN** the audit client writes an event
- **THEN** the outgoing metadata carries principal id `service-identity`, type `service` and scope `audit.write`, and no caller principal is forwarded
- **VERIFIED BY**: `identity` `internal/upstream` `TestAuditUsesServicePrincipal`

#### Scenario: User enforcement: Change failure after audit keeps the audit row
- **WHEN** the audit write succeeds and the transaction then fails with an internal error
- **THEN** the RPC returns `Internal`, the user row and sessions are unchanged, no outbox row exists, and the audit event already written is not retracted
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusTxFailureAfterAudit`

#### Scenario: User enforcement: Status change and revokes are atomic
- **WHEN** the outbox insert for the second `SessionRevoked` fails during a suspend of a user with 3 sessions
- **THEN** the user status is unchanged, all 3 sessions are still active and no outbox row exists
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusRollsBackOnOutboxFailure`

#### Scenario: User enforcement: Restrict revokes sessions and keeps the user able to log in
- **WHEN** an admin restricts a seller with 2 active sessions
- **THEN** `sessions_revoked` is 2, status is `restricted`, and a subsequent Login with the correct password succeeds
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusRestrictRevokesSessions`

#### Scenario: User enforcement: Reinstating to active revokes nothing
- **WHEN** an admin sets a restricted user with 1 active session to `active` with reason code `other`, and in a second case sets a suspended user with an `until` to `active`
- **THEN** `sessions_revoked` is 0, the session stays active, and the user has status `active`, `status_reason` `other`, no `status_until` and `status_changed_at` updated
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusActiveRevokesNothing`

#### Scenario: User enforcement: Setting the same status updates reason and until
- **WHEN** an admin suspends an already suspended user who has 1 active session with a later `until`
- **THEN** the call succeeds with `sessions_revoked` = 1, `status_until` holds the new value, one audit event is written, 1 `SessionRevoked` row and one `UserStatusChanged` with `previous_status` `suspended` are enqueued
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusSuspendExtend`

#### Scenario: User enforcement: Unknown user is NotFound without audit
- **WHEN** an admin calls SetUserStatus with a user id that does not exist
- **THEN** the RPC returns `NotFound` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusNotFoundNoAudit`

#### Scenario: User enforcement: Admin cannot change their own status
- **WHEN** an admin calls SetUserStatus with their own user id
- **THEN** the RPC returns `FailedPrecondition`, the fake audit writer receives 0 calls and the user row is unchanged
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusSelfRefused`

#### Scenario: User enforcement: Admin cannot change another admin
- **WHEN** an admin calls SetUserStatus on a user holding role `admin`
- **THEN** the RPC returns `FailedPrecondition`, the fake audit writer receives 0 calls and the user row is unchanged
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusAdminTargetRefused`

#### Scenario: User enforcement: Invalid input is rejected before any audit
- **WHEN** an admin calls SetUserStatus with, in turn, status UNSPECIFIED, an unset `reason`, an unknown `reason`, `EMPLOYMENT_ENDED`, `EMPLOYMENT_RESTORED`, a text `reason_code` alone, a `note` of 501 characters, an empty `user_id`, `SUSPENDED` without `until`, `SUSPENDED` with `until` equal to now, `SUSPENDED` with `until` in the past, and `BANNED` with `until` set
- **THEN** each call returns `InvalidArgument` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusInvalidInput`

#### Scenario: User enforcement: Input boundaries are accepted
- **WHEN** an admin calls SetUserStatus with each of the seven reasons a caller may name, a 500-character `note`, and `SUSPENDED` with `until` one second after now
- **THEN** the call succeeds and the audit event carries the full note
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusInputBoundaries`

#### Scenario: User enforcement: Non-admin cannot set a status
- **WHEN** a caller holding the seller scopes or the scope `admin` alone, and in a second case a caller with no principal, calls SetUserStatus
- **THEN** the first call returns `PermissionDenied`, the second returns `Unauthenticated`, and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusRequiresAdminScope`

#### Scenario: User enforcement: Audit metadata never leaks into logs
- **WHEN** SetUserStatus runs with log and span capture enabled and a note containing a marker string
- **THEN** zero captured log lines and span attributes contain the note
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusNoteNeverLogged`

### Requirement: Status changes publish SessionRevoked and UserStatusChanged

For target status `restricted`, `suspended` or `banned`, `SetUserStatus` SHALL enqueue in the same transaction one `SessionRevoked` outbox row per session it revokes (same event shape and `expires_at` = now + access TTL as `SessionService.RevokeSession`), followed by exactly one `UserStatusChanged` row with `user_id`, `status`, `previous_status`, `reason_code`, `until` and `changed_at`. For target `active` it SHALL enqueue only `UserStatusChanged`. All rows SHALL be published on topic `identity.events` with the user id as key and `UserStatusChanged` SHALL use envelope type `platform.identity.v1.UserStatusChanged`.

#### Scenario: User enforcement: One SessionRevoked per session then one UserStatusChanged
- **WHEN** an admin suspends a user with 3 active sessions
- **THEN** the outbox holds 3 `SessionRevoked` rows, each with a distinct session id and `expires_at` = now + access TTL (+/- 5 s), followed by 1 `UserStatusChanged` row with status `suspended`, previous status `active` and `until` set
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusOutboxRows`

#### Scenario: User enforcement: Events keep per-user order
- **WHEN** the outbox relayer publishes the rows of one SetUserStatus
- **THEN** the `UserStatusChanged` is published after all `SessionRevoked` rows of that call and all rows use the user id as key
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusOutboxOrderPG`

#### Scenario: User enforcement: Event carries no note and no username
- **WHEN** a `UserStatusChanged` envelope is decoded after a ban with a note
- **THEN** its fields are only the contract fields and the serialized payload does not contain the note text or the username
- **VERIFIED BY**: `identity` `internal/events` `TestUserStatusChangedPayloadMinimal`

#### Scenario: User enforcement: User without sessions still emits the status event
- **WHEN** an admin bans a user who has no active session
- **THEN** `sessions_revoked` is 0, no `SessionRevoked` row is written and exactly 1 `UserStatusChanged` row is written
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusNoSessions`

#### Scenario: User enforcement: Already revoked sessions are not revoked twice
- **WHEN** an admin bans a user who has 1 active and 2 already revoked sessions
- **THEN** `sessions_revoked` is 1 and exactly 1 `SessionRevoked` row is written
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusSkipsRevokedSessions`

#### Scenario: User enforcement: Refresh tokens of revoked sessions are dead
- **WHEN** a user is banned and the previously issued refresh token of one of their sessions is presented to RefreshSession
- **THEN** the call returns `Unauthenticated` (unknown token) and no session row changes
- **VERIFIED BY**: `identity` `internal/identity` `TestBannedUserRefreshTokenDead`

### Requirement: Admin lists and finds users

`AccountAdminService.ListUsers` SHALL, for a principal of type user holding the staff permission `user.view`, return users ordered by creation time, newest first, filtered by `status` when given and by `query` as an exact user id, an exact phone number in any spelling, an exact confirmed email address, or a display name prefix without case. Each row SHALL carry the display name and a masked login: the last three digits of the phone number, or the first character and the domain of the address. It SHALL NOT carry the full number or address. It SHALL page with `common.v1.PageRequest` (default 20, maximum 100, larger values clamped) and SHALL NOT return the password hash. It SHALL NOT write an audit event.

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
- **WHEN** a seller or a caller with the scope `admin` alone, and in a second case an anonymous caller, calls ListUsers
- **THEN** the first call returns `PermissionDenied` and the second returns `Unauthenticated`
- **VERIFIED BY**: `identity` `internal/rpc` `TestListUsersRequiresAdminScope`

### Requirement: Deleted is a final status

`SetUserStatus` SHALL refuse an account with status `deleted` with `FailedPrecondition` before it writes an audit event, and SHALL check the status again under the row lock of its transaction. It SHALL NOT accept `USER_STATUS_DELETED` as the new status. `ListUsers` SHALL report an erased account as `USER_STATUS_DELETED` and SHALL accept that status as a filter.

#### Scenario: User enforcement: An erased account keeps its status
- **WHEN** an admin calls `SetUserStatus` with `ACTIVE`, `RESTRICTED`, `SUSPENDED` or `BANNED` on an erased account
- **THEN** each call returns `FailedPrecondition`, the account stays `deleted`, and no audit event, `UserStatusChanged` or `SessionRevoked` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOnAnErasedUserIsRefusedWithoutAudit`, `contexts/identity/identity/internal/store/set_status_erased_pg_test.go` `TestSetStatusOnAnErasedUserIsRefusedAndKeepsItDeleted_Postgres`

#### Scenario: User enforcement: An erasure during the status change wins
- **WHEN** the erasure commits after the audit event of `SetUserStatus` was written and before its transaction
- **THEN** the call returns `FailedPrecondition`, the account stays `deleted` and no `UserStatusChanged` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOfAUserErasedDuringTheAuditIsRefused`

#### Scenario: User enforcement: Admin finds erased accounts by status
- **WHEN** an admin lists users with status `DELETED`
- **THEN** the response holds only erased accounts, each with status `USER_STATUS_DELETED`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/accountadmin_deleted_status_test.go` `TestListUsersReportsAndFiltersErasedAccountsAsDeleted`

#### Scenario: User enforcement: Admin cannot set the deleted status
- **WHEN** an admin calls `SetUserStatus` with status `DELETED`
- **THEN** the call returns `InvalidArgument` and the status is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/accountadmin_deleted_status_test.go` `TestAnAdminCannotSetTheDeletedStatus`

### Requirement: The status of staff is set only by the staff service

`SetUserStatus` SHALL refuse a target with the role `staff` or `admin` with `FAILED_PRECONDITION`, decided under the lock of the user row. The users page SHALL show such a row without the form, with a link to the page of the person for a viewer with `staff.manage` and with the plain name for every other viewer.

#### Scenario: Staff status: Refused
- **WHEN** an owner bans a staff member and another owner through `SetUserStatus`
- **THEN** both calls fail with `FAILED_PRECONDITION`, and status and sessions are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_status_test.go` `TestSetUserStatusRefusesStaffAndOwners`

#### Scenario: Staff status: A new owner at the same moment
- **WHEN** a member is made an owner while a ban of the member runs
- **THEN** no banned owner exists
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_owner_pg_test.go` `TestABanAndANewOwnerDoNotMix`

#### Scenario: Staff status: The users page
- **WHEN** the users page has a buyer and a staff member, for a viewer with `staff.manage` and for one without it
- **THEN** only the buyer has the form, and the other has a link to the page of the person for the first viewer and the plain name for the second
- **VERIFIED BY**: `apps/admin/src/features/admin/UsersView.test.tsx` `staff have a link and no form`; `apps/admin/src/features/admin/UsersView.test.tsx` `staff have no link without staff.manage`; `apps/admin/src/app/admin/users/page.test.tsx` `links a staff row only with staff.manage`

### Requirement: The time of a status change follows the commit order

The time of a status change SHALL be the later of the clock and one microsecond after the stored time of the last change, and `UserStatusChanged` SHALL carry the stored time.

#### Scenario: Status time: Never goes back
- **WHEN** the status of an account changes while the stored time of its last change is later than the clock
- **THEN** the change is stored and announced with a time later than the stored one
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_owner_rights_test.go` `TestAStaffStatusTimeFollowsTheOrderOfTheChanges`; `contexts/identity/identity/internal/store/status_time_pg_test.go` `TestAStatusTimeNeverGoesBack`
