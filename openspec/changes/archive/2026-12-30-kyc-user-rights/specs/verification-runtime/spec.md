## MODIFIED Requirements

### Requirement: Errors, auth and logs go through the SDK without leaking data

Handlers SHALL authorize with SDK `auth` and map errors with one `grpcx.ErrorTable`; a panicking handler SHALL return `Internal` and the server SHALL keep serving. An error that is not in the table SHALL be sent as `Internal` "internal error" with the cause only in the log. `doc_type` and `doc_ref` SHALL NOT appear in any log line or error string. Principal rules are unchanged, and the one check the SDK does not make stays in `internal/rpc`: a type guard that runs first in every handler and returns `Unauthenticated` when the principal type is anything other than `user`, `service` or `anonymous` (empty or unrecognised), whatever scopes it carries. The SDK takes the type as a raw string from `x-principal-type` and only treats an empty id, the id `anonymous` or the type `anonymous` as anonymous, so a forwarded type such as `robot` would otherwise pass `auth.RequirePrincipal` and `auth.RequireScopes`; the old interceptor mapped every unknown string to unspecified and refused it, and that fail-closed behaviour is kept. SubmitKyc needs a user principal, an anonymous, identity-less, typeless or unrecognised-type caller is `Unauthenticated`, a service principal is `PermissionDenied` for user-owned RPCs. GetVerificationStatus with an empty or own `user_id` needs a user principal (the type check stays in the handler, because `auth.RequirePrincipal` also accepts a service principal); another user's status needs, for a user, the staff permission `kyc.view`, and for a service the scope `verification.read`.

#### Scenario: Domain errors map to their codes
- **WHEN** the handler returns each of empty doc type, empty doc ref, empty id, invalid decision, unknown id and already reviewed
- **THEN** the codes are InvalidArgument for the first four, NotFound and FailedPrecondition for the last two
- **VERIFIED BY**: `verification` `internal/rpc` `TestErrorTableMapsDomainErrors`

#### Scenario: Internal cause is hidden
- **WHEN** the repository fails with an error whose text contains "password=secret"
- **THEN** the caller receives `Internal` with message "internal error" and the text does not appear in the response
- **VERIFIED BY**: `verification` `internal/rpc` `TestMapErrHidesInternalCause`

#### Scenario: A panic does not stop the server
- **WHEN** a handler panics and a second call follows
- **THEN** the first returns `Internal` and the second succeeds
- **VERIFIED BY**: `verification` `internal/rpc` `TestPanicReturnsInternalAndKeepsServing`

#### Scenario: Anonymous and service callers are refused
- **WHEN** an anonymous principal, no principal, and a service principal call SubmitKyc
- **THEN** the first two return `Unauthenticated` and the service principal returns `PermissionDenied`
- **VERIFIED BY**: `verification` `internal/rpc` `TestAnonymousAndNoPrincipalAreUnauthenticated`

#### Scenario: A principal with no type is refused
- **WHEN** a principal with a non-empty id, the `admin` scope and an unspecified type calls SubmitKyc, ReviewKyc and GetVerificationStatus for another user
- **THEN** all three return `Unauthenticated`, no audit write is made and no submission changes
- **VERIFIED BY**: `verification` `internal/rpc` `TestTypelessPrincipalUnauthenticated`

#### Scenario: A principal with an unrecognised type is refused
- **WHEN** a principal with a non-empty id, the `admin` scope and `x-principal-type=robot` calls SubmitKyc, ReviewKyc and GetVerificationStatus for another user
- **THEN** all three return `Unauthenticated`, no audit write is made and no submission changes
- **VERIFIED BY**: `verification` `internal/rpc` `TestUnknownTypePrincipalUnauthenticated`

#### Scenario: Service principal cannot read own status
- **WHEN** a service principal calls GetVerificationStatus with an empty `user_id`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `verification` `internal/rpc` `TestStatusServicePrincipalDenied`

#### Scenario: Non-admin cannot read another user's status
- **WHEN** user "u-2" without `kyc.view` calls GetVerificationStatus for "u-1"
- **THEN** the call returns `PermissionDenied` and the response carries no status
- **VERIFIED BY**: `verification` `internal/rpc` `TestStatusOtherUserNeedsAdmin`

#### Scenario: Admin can read another user's status
- **WHEN** a member of staff with `kyc.view` calls GetVerificationStatus for "u-1" who has a PENDING submission
- **THEN** the call returns PENDING for "u-1"
- **VERIFIED BY**: `verification` `internal/rpc` `TestStatusAdminReadsOtherUser`

#### Scenario: Anonymous caller cannot read a status
- **WHEN** an anonymous principal and a call with no principal request GetVerificationStatus
- **THEN** both return `Unauthenticated`
- **VERIFIED BY**: `verification` `internal/rpc` `TestStatusAnonymousUnauthenticated`

#### Scenario: A buyer cannot review
- **WHEN** a user without `kyc.decide` calls ReviewKyc
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `verification` `internal/rpc` `TestBuyerCannotReview`

#### Scenario: Submit then review through the handler
- **WHEN** a buyer submits KYC, an admin approves it, and the buyer reads the status
- **THEN** the status is VERIFIED with the badge granted
- **VERIFIED BY**: `verification` `internal/rpc` `TestHandlerSubmitReviewFlow`

#### Scenario: Two users do not see each other's status
- **WHEN** users "alice" and "bob" each submit and each reads their own status
- **THEN** each response carries only the caller's own submission
- **VERIFIED BY**: `verification` `internal/rpc` `TestTwoUsersDoNotSeeEachOthersStatus`

#### Scenario: A service principal cannot submit
- **WHEN** a service principal calls SubmitKyc
- **THEN** the call returns `PermissionDenied` and no submission is stored
- **VERIFIED BY**: `verification` `internal/rpc` `TestServicePrincipalCannotSubmit`

#### Scenario: An admin can review someone else
- **WHEN** a member of staff with `kyc.decide` reviews a buyer's PENDING submission
- **THEN** the call succeeds and the status is VERIFIED
- **VERIFIED BY**: `verification` `internal/rpc` `TestAdminCanReviewSomeoneElse`

#### Scenario: A review decision is final through the handler
- **WHEN** admin "admin_1" approves a PENDING submission and admin "admin_2" then rejects it
- **THEN** the second call returns `FailedPrecondition` and the owner's status is still VERIFIED
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewIsFinal`

#### Scenario: Document references never reach the logs
- **WHEN** a SubmitKyc with doc_ref "secret-doc-ref" fails in the repository and the logger output is captured
- **THEN** the captured log contains no "secret-doc-ref" and no doc_type value
- **VERIFIED BY**: `verification` `internal/rpc` `TestDocRefNeverLogged`
