# identity-refusal-causes Specification

## Purpose
Defines the refusal reasons and codes of identity and verification, and the checks of a delivery phone and address.

## Requirements

### Requirement: A staff refusal names its cause

Every refusal of the staff and account administration calls for a state or a limit SHALL carry an `ErrorInfo` of the domain `identity` with one reason per cause, and a limit SHALL be in the metadata as `limit`.

#### Scenario: Each staff refusal has its own reason
- **WHEN** an owner makes a call that the state of an account or group refuses
- **THEN** the reason names that cause: `ACCOUNT_EXISTS`, `GROUP_NAME_TAKEN`, `GROUP_UNKNOWN`, `STAFF_IS_OWNER`, `EMPLOYMENT_ENDED`, `EMPLOYMENT_NOT_ENDED`, `OWN_PASSWORD_RESET`, `OWNER_NOT_ELIGIBLE`, `OWNER_SHOPS` or `LAST_OWNER`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestStaffRefusalsNameTheirCause`

#### Scenario: A staff limit is sent with its number
- **WHEN** a staff name, group name, group description or list of groups is over its limit
- **THEN** the reason names the field and the metadata holds the limit
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestStaffInputLimitsNameTheLimit`

#### Scenario: A refused status change names its target
- **WHEN** staff change their own status, the status of a work account, or send a note of 501 characters
- **THEN** the reason is `OWN_STATUS`, `WORK_ACCOUNT_TARGET` or `STATUS_NOTE_TOO_LONG`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestStatusRefusalsNameTheTarget`

### Requirement: A refusal to an account holder names its cause

Every refusal a person can reach on the own account SHALL carry a reason, and the number or the time of a limit SHALL be in the metadata.

#### Scenario: A blocked login says when to retry
- **WHEN** the sixth wrong password is sent
- **THEN** the reason `LOGIN_BACKOFF` carries `retry_at` in RFC 3339
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestLoginBackoffAnswer`

#### Scenario: Account mail refusals name their cause
- **WHEN** a person resends without a pending address, or asks twice at once
- **THEN** the reason is `NO_PENDING_EMAIL`, or `MAIL_LIMIT` with the limit, the window, the interval and `retry_at` in RFC 3339
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestAccountEmailErrorCodes`

#### Scenario: The handoff limit is sent
- **WHEN** an eleventh handoff code is asked while ten live
- **THEN** the reason `HANDOFF_LIMIT` carries the limit 10
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/handoff_test.go` `TestHandoffRPCAuthz`

#### Scenario: A refused password names the rule
- **WHEN** a new password has three characters
- **THEN** the reason `PASSWORD_LENGTH_INVALID` carries the minimum and the maximum
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/forced_password_change_test.go` `TestForcedChange_PasswordPolicyRejectsThreeChars`

#### Scenario: A refused seller onboarding names its cause
- **WHEN** an account that is not active, or has no buyer role, asks to become a seller
- **THEN** the reason is `ACCOUNT_NOT_ACTIVE` or `ROLE_NOT_ELIGIBLE`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/become_seller_test.go` `TestBecomeSellerRPCNonActivePermissionDenied`, `contexts/identity/identity/internal/rpc/become_seller_test.go` `TestBecomeSellerRPCLabelerPermissionDenied`

#### Scenario: A refused account deletion names its cause
- **WHEN** a work account asks for deletion, or a deletion that is not pending is cancelled
- **THEN** the reason is `WORK_ACCOUNT_NOT_DELETABLE` or `NO_PENDING_DELETION`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAWorkAccountCannotAskForItsDeletion`, `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestCancelAccountDeletionNothingPendingRejected`

### Requirement: The database holds the code lists of identity

The identity tables SHALL have a CHECK for every code that the Go code alone checked: user roles, status reason, consent purpose and source, account mail purpose, handoff target and staff permission. Each list SHALL equal the list of the code.

#### Scenario: The checks list the codes of the code
- **WHEN** the constraint definitions are read
- **THEN** each holds exactly the codes of its Go or contract list
- **VERIFIED BY**: `contexts/identity/identity/internal/store/checks_pg_test.go` `TestCodeChecksListTheGoCodes`

#### Scenario: A code outside a list is refused
- **WHEN** a row is written with a role, status reason, consent purpose, mail purpose or handoff target that is not in the list
- **THEN** the database rejects the write
- **VERIFIED BY**: `contexts/identity/identity/internal/store/checks_pg_test.go` `TestACodeOutsideAListIsRefused`
