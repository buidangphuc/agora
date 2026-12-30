# kyc-user-staff-access Specification

## Purpose
Who of the staff reads and decides on seller documents and on accounts.

## Requirements

### Requirement: Seller documents have three rights

`verification` SHALL ask a principal of type user for `kyc.view` in `ListKycSubmissions` and in `GetVerificationStatus` of somebody else, for `kyc.open_document` in `GetKycDocumentUrl` and for `kyc.decide` in `ReviewKyc`. The scope `admin` alone SHALL open none of them. A service SHALL keep `verification.read` for `GetVerificationStatus` and SHALL open none of the others, also with a permission name in its token. A user SHALL still read and send the own documents without a permission. A reviewer SHALL still not decide on the own submission. `ReviewKyc` and `GetKycDocumentUrl` SHALL write their audit entry first for every caller.

#### Scenario: KYC rights: One permission each
- **WHEN** a visitor, a seller, a token with `admin` only, a service with all three names, and members with exactly one permission call the four RPCs
- **THEN** only the holder of the permission of the RPC gets an answer, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/staff_access_test.go` `TestEachKycCallNeedsItsPermission`

#### Scenario: KYC rights: Audited
- **WHEN** a member with the permission opens a document and decides, and again while `audit` is down
- **THEN** the first two write one entry each with the id of the member, the others are `UNAVAILABLE` and change nothing
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/staff_access_test.go` `TestStaffKycCallsAreAuditedFirst`

#### Scenario: KYC rights: The verification team
- **WHEN** a member of a group with `kyc.view` and `kyc.decide` signs in, approves the documents of a seller, and asks for a file; and a member of a voucher group opens the page
- **THEN** the seller is verified, the file is refused with HTTP 403 and has no link on the screen, and the second member sees "Không có quyền"
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/verification_team.feature` `Verification team: Decides without opening a file`

### Requirement: Accounts have two rights

`identity` SHALL ask a principal of type user for `user.view` in `ListUsers` and for `user.set_status` in `SetUserStatus`. The scope `admin` alone SHALL open neither. `GetAccountStats` SHALL need `insight.view` and `CreateLabeler` `staff.manage` (`remaining-staff-access`). `SetUserStatus` SHALL keep its audit entry, its refusal of staff, owners and the caller as a target, and the end of the sessions.

#### Scenario: Account rights: One permission each
- **WHEN** a visitor, a seller, a token with `admin` only, a service with both names, and members with one permission call the four RPCs of `AccountAdminService`
- **THEN** each call opens only for the permission or scope named above
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_access_test.go` `TestEachAccountCallNeedsItsPermission`

#### Scenario: Account rights: Staff cannot touch staff
- **WHEN** a member with `user.set_status` sets the status of another member, of an owner and of the own account
- **THEN** each is refused as it is for the owner today, and nothing changes
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/enforcement_staff_test.go` `TestAMemberCannotSetTheStatusOfStaff`

#### Scenario: Account rights: The user team
- **WHEN** a member of a group with `user.view` and `user.set_status` suspends a seller on the screen, and a member with `user.view` only opens the same page
- **THEN** the seller is suspended and the audit log names the first member, and the second sees the list without the buttons and gets HTTP 403 for the call
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/user_team.feature` `User team: Suspends a seller`

### Requirement: The catalogue holds the five permissions

The permission catalogue SHALL hold `kyc.view`, `kyc.open_document` and `kyc.decide` in the area `kyc`, and `user.view` and `user.set_status` in the area `user`. `kyc.open_document` and `user.set_status` SHALL be sensitive. The owner SHALL hold all of them through the catalogue. No service scope SHALL have one of these names.

#### Scenario: Five permissions: Three places agree
- **WHEN** the catalogue file, the Go constants and the list of the admin app are compared
- **THEN** they are equal, and a new token of the owner holds the five names
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`; `apps/admin/src/domain/staffPermissions.contract.test.ts` `the labels cover the contract file`; `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestTheOwnerHoldsTheWholeCatalogue`

#### Scenario: Five permissions: No other scope has the name
- **WHEN** the five names are compared with the scopes of the other roles and of the services
- **THEN** a name that is not only in the catalogue is refused by the check
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestStaffPermissionsClashWithNoOtherScope`
