# staff-access Specification

## Purpose
Accounts, groups and permissions of staff: the catalogue, what a token carries, who may change them, and that one active owner always remains.

## Requirements

### Requirement: The catalogue of staff permissions is code

The permissions of staff SHALL be listed in `contracts/testdata/staff-permissions.json` with `name`, `area`, `sensitive`, `owner_only` and, for a permission that changes something, `view`. `packages/go/pkg/staffperm` and `apps/admin` SHALL hold the same list, proven by a test on each side. The list SHALL hold at least `voucher.view`, `voucher.edit`, `campaign.view`, `campaign.edit` and `staff.manage` (owner only). No name SHALL equal a service-only scope or a scope of the roles buyer, seller and labeler.

#### Scenario: Staff catalogue: The code and the file agree
- **WHEN** the names, areas and flags of `staffperm` are compared with the file
- **THEN** they are equal, and a name that is missing on one side fails the test
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`; `apps/admin/src/domain/staffPermissions.contract.test.ts` `the labels cover the contract file`

#### Scenario: Staff catalogue: No clash with other scopes
- **WHEN** the catalogue is compared with the service-only scopes and the scopes of buyer, seller and labeler
- **THEN** no name is in both, and `staff.manage` is not grantable to a group
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestStaffPermissionsClashWithNoOtherScope`

### Requirement: A token carries the permissions of the groups of a person

At sign-in, refresh and `BecomeSeller` `identity` SHALL sign the scopes of the roles plus the union of the permissions of the groups of the person that are in use. The role `staff` SHALL carry exactly what a visitor may read: `listing.read`, `search:read` and `shop.read`. The role `admin` SHALL carry its present scopes and the whole catalogue. WHEN the status of the account is not `active`, THE SYSTEM SHALL sign no permission of the catalogue. A permission that the catalogue does not know SHALL be left out. Sign-in SHALL read roles and permissions in the transaction that creates the session, after the lock on the user row. The access token of an account with the role `staff` or `admin` SHALL live at most 15 minutes.

#### Scenario: Staff token: The union of two groups
- **WHEN** a member of a group with `voucher.view` and `voucher.edit` and of a group with `campaign.view` signs in and later refreshes
- **THEN** both tokens carry the three permissions and the scopes of a visitor, and nothing else
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_token_test.go` `TestAStaffTokenCarriesTheUnionOfItsGroups`

#### Scenario: Staff token: No group
- **WHEN** a staff account without a group signs in
- **THEN** the token carries only the scopes of a visitor
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_token_test.go` `TestAStaffMemberWithoutAGroupReadsLikeAVisitor`

#### Scenario: Staff token: The owner holds the catalogue
- **WHEN** the owner signs in
- **THEN** the token carries every name of the catalogue and every scope of before
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestTheOwnerHoldsTheWholeCatalogue`

#### Scenario: Staff token: A restricted member loses the permissions
- **WHEN** a member with status `restricted` signs in
- **THEN** the token carries no permission of the catalogue
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestOnlyAnActiveAccountHasStaffPermissions`

#### Scenario: Staff token: It lives 15 minutes
- **WHEN** a staff member, the owner and a buyer sign in and refresh, with a token life of one hour configured
- **THEN** the first two get 15 minutes and the buyer one hour
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_token_test.go` `TestTokensOfStaffAndOwnerLive15Minutes`

#### Scenario: Staff token: A removal during a sign-in
- **WHEN** 20 sign-ins of a member run while the member is taken out of the group
- **THEN** no session that is still valid afterwards was created with the permission
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestARemovalDuringSignInsLeavesNoLiveSessionWithTheRight`

### Requirement: The owner creates groups with permissions of the catalogue

`StaffService.CreateStaffGroup` SHALL need `staff.manage` and SHALL store a name of 1 to 60 characters, a description of at most 300 and 1 to 50 permissions. A name that a group in use has, ignoring case, SHALL fail with `ALREADY_EXISTS`. A permission that is unknown, owner only, or a service-only scope, and a permission without its `view`, SHALL fail with `INVALID_ARGUMENT` and store nothing. `ListStaffGroups` SHALL return the groups in use by name with their permissions and number of members.

#### Scenario: Staff group: It is created and listed
- **WHEN** the owner creates "Đội voucher" with `voucher.view` and `voucher.edit` and lists the groups
- **THEN** the list has it with both permissions and 0 members, and the audit log has `staff_group.create`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestTheOwnerCreatesAGroup`; `contexts/identity/identity/internal/store/staff_pg_test.go` `TestGroupsAreListedWithPermissionsAndMembers`

#### Scenario: Staff group: Refused permissions
- **WHEN** a group is created with `staff.manage`, with `audit.write`, with `admin`, with `voucher.fly`, or with `voucher.edit` without `voucher.view`
- **THEN** each call fails with `INVALID_ARGUMENT`, no group exists and nothing is audited
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestAGroupRefusesPermissionsThatAreNotGrantable`

#### Scenario: Staff group: A taken name
- **WHEN** a second group is created with the name in other letters
- **THEN** it fails with `ALREADY_EXISTS`
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestAGroupNameIsTakenIgnoringCase`

### Requirement: The owner creates staff accounts

`StaffService.CreateStaff` SHALL need `staff.manage` and SHALL create an account with the role `staff` only, a name, a confirmed phone number or email address, the given groups, and a one-time password that must be changed at the first sign-in, as `CreateLabeler` does. An identifier that has an account SHALL fail with `ALREADY_EXISTS`, and an unknown group with `INVALID_ARGUMENT`, storing nothing. `ListStaff` SHALL return the accounts with the role `staff` with a masked login, groups, status and last sign-in. No consent row and no `UserRegistered` SHALL be written, and account figures SHALL NOT count staff.

#### Scenario: Staff account: The first sign-in
- **WHEN** the owner creates a member in "Đội voucher" and the member signs in with the one-time password
- **THEN** the token has no scope until the password is changed, and afterwards the permissions of the group
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_token_test.go` `TestAStaffMemberChangesTheOneTimePasswordFirst`; `contexts/identity/identity/internal/rpc/staff_test.go` `TestTheOwnerCreatesAStaffAccount`

#### Scenario: Staff account: A taken identifier
- **WHEN** the owner creates a member with the phone number of a buyer
- **THEN** it fails with `ALREADY_EXISTS` and the buyer is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestAStaffAccountNeedsAFreeIdentifier`

#### Scenario: Staff account: It is not a customer
- **WHEN** an account with the role `staff` exists and the account figures are read
- **THEN** the figures do not count it
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestStaffAreNotCountedAsCustomers`

### Requirement: The groups of a person are set as a whole, and a removal ends the sessions

`StaffService.SetStaffGroups` SHALL need `staff.manage` and SHALL replace the groups of an account with the role `staff` by the given ones, at most 20. WHEN a group is taken away, THE SYSTEM SHALL revoke every live session of the person with one `SessionRevoked` each, in the same transaction; WHEN groups are only added, it SHALL revoke none. An id without the role `staff` SHALL fail with `NOT_FOUND` and an unknown or archived group with `INVALID_ARGUMENT`. The change SHALL lock the group rows and then the user row.

#### Scenario: Staff groups: A removal ends the sessions
- **WHEN** a member with 2 sessions is taken out of one of two groups
- **THEN** both sessions are revoked with one event each, and the next sign-in has the smaller set
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestTakingAGroupAwayRevokesEverySession`

#### Scenario: Staff groups: An addition ends nothing
- **WHEN** a member gets one more group
- **THEN** no session is revoked and the next refresh has the larger set
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestAddingAGroupRevokesNothing`

#### Scenario: Staff groups: Not a member of staff
- **WHEN** the owner sets groups for a buyer, for the owner account and for an unknown id
- **THEN** each call fails with `NOT_FOUND` and nothing is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestGroupsAreOnlyForStaffAccounts`

#### Scenario: Staff groups: Two changes at once
- **WHEN** two changes of the same member run at the same time
- **THEN** the groups equal one of the two sets
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestTwoChangesOfOneMemberDoNotMix`

### Requirement: Only the owner manages staff, and every change is audited first

Every RPC of `StaffService` SHALL answer `UNAUTHENTICATED` without a principal and `PERMISSION_DENIED` without `staff.manage`, at the edge and in `identity`. `CreateStaff`, `SetStaffGroups` and `CreateStaffGroup` SHALL write `staff.create`, `staff.set_groups` and `staff_group.create` before the change is committed; IF the audit write fails, THEN the call SHALL fail with `UNAVAILABLE` and change nothing. The entry SHALL hold group ids or permission names, added and removed, and no phone number, address or password.

#### Scenario: Staff access: Who is refused
- **WHEN** a visitor, a buyer, a seller, a labeler, a voucher member and a token with `admin` but without `staff.manage` call each RPC
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestStaffServiceIsForTheOwnerOnly`; `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`

#### Scenario: Staff access: Audit is down
- **WHEN** the audit write fails for each of the three changes
- **THEN** the call fails with `UNAVAILABLE` and no account, group or membership is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestAStaffChangeWithoutAuditIsRefused`

#### Scenario: Staff access: The entry holds no contact data
- **WHEN** a member is created with a phone number and set to other groups
- **THEN** no audit metadata holds the number, the name or the password
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_test.go` `TestStaffAuditEntriesHoldNoContactData`

### Requirement: A staff account stays a work account

`BecomeSeller` and `CreateHandoffCode` SHALL refuse an account with the role `staff` with `PERMISSION_DENIED`, and `Register` SHALL NOT create one. The erasure of an account SHALL delete its memberships.

#### Scenario: Work account: Refused ways out
- **WHEN** a staff member calls `BecomeSeller` and `CreateHandoffCode`
- **THEN** both fail with `PERMISSION_DENIED`, and the roles are still `["staff"]`
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_account_test.go` `TestAStaffAccountCannotSellOrHandOff`

#### Scenario: Work account: Register
- **WHEN** a visitor registers with the role `staff`
- **THEN** the account has the role `buyer`
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_account_test.go` `TestRegisterDoesNotMakeStaff`

#### Scenario: Work account: Erasure
- **WHEN** the account of a member is erased
- **THEN** no membership of it is left
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_pg_test.go` `TestTheErasureDeletesMemberships`

### Requirement: A voucher team runs vouchers and nothing else

A member of a group with `voucher.view` and `voucher.edit` SHALL be able to list, create, change and stop platform vouchers in the admin app, and SHALL be refused every other area.

#### Scenario: Voucher team: From the group to the voucher
- **WHEN** the owner creates the group "Đội voucher" and a member on the screens, and the member signs in and changes the password
- **THEN** the member lands on the vouchers, sees one menu item, and creates and stops a voucher
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_groups.feature` `Voucher team: From the group to the voucher`

#### Scenario: Voucher team: Everything else is refused
- **WHEN** the member opens `/admin/users` and `/admin/campaigns` and calls `ListUsers`, `ListCampaigns` and `ResolvePayout`
- **THEN** the pages say "Không có quyền" and the calls answer HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_groups.feature` `Voucher team: Everything else is refused`

#### Scenario: Voucher team: The right is taken away
- **WHEN** the owner takes the group away while the member is signed in
- **THEN** a call with the old token answers HTTP 401 within 10 seconds, and the audit log has the grant and the removal
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_groups.feature` `Voucher team: The right is taken away`

### Requirement: A group can be changed and archived

`UpdateStaffGroup` SHALL replace name, description and permissions of a group in use with the rules of `CreateStaffGroup`. WHEN a permission is taken away, THE SYSTEM SHALL revoke every live session of every member in the same transaction; other changes SHALL revoke none. `ArchiveStaffGroup` SHALL set `archived_at`, delete the memberships and revoke the sessions of the members; the name SHALL be free again. An unknown or archived group SHALL be `NOT_FOUND`. Both SHALL lock the group for update and then the members by id.

#### Scenario: Change a group: A permission is taken away
- **WHEN** a group with 3 members loses `voucher.edit`, and a fourth person is in another group
- **THEN** exactly the sessions of the 3 are revoked with one event each, and their next token lacks it
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_group_change_pg_test.go` `TestTakingAPermissionAwayRevokesTheMembers`

#### Scenario: Change a group: Other changes
- **WHEN** the name changes and a permission is added
- **THEN** no session is revoked, and a refresh has the new permission
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_group_change_pg_test.go` `TestAddingAPermissionRevokesNothing`

#### Scenario: Change a group: Refused
- **WHEN** a group is changed to a taken name, to `staff.manage`, to an edit right without its view, or is archived already
- **THEN** the calls fail with `ALREADY_EXISTS`, `INVALID_ARGUMENT` twice and `NOT_FOUND`, and nothing is audited
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestAChangedGroupKeepsTheRules`

#### Scenario: Change a group: Archive
- **WHEN** a group with 2 members is archived and a new one takes its name
- **THEN** both lose the rights and their sessions, and the new group exists
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_group_change_pg_test.go` `TestAnArchivedGroupFreesItsNameAndItsMembers`

#### Scenario: Change a group: A new member at the same moment
- **WHEN** 20 members are added while the group loses a permission
- **THEN** no live session carries it afterwards, and no call deadlocks
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_group_change_pg_test.go` `TestAChangeAndNewMembersDoNotMix`

### Requirement: Employment ends and can be restored

`EndStaff` SHALL delete the memberships, set the status `banned` with the reason `employment_ended`, revoke the sessions, void open password mails and publish `UserStatusChanged`, in one transaction. An owner and a person whose employment has ended SHALL be `FAILED_PRECONDITION`. `RestoreStaff` SHALL work only after `EndStaff`: status `active`, no group, a new one-time password that must be changed. `SetStaffGroups` and `ResetStaffPassword` SHALL refuse a person whose employment has ended.

#### Scenario: End employment: The person is out
- **WHEN** a member with 2 sessions and 2 groups is ended
- **THEN** both sessions are revoked, no membership is left, and signing in is refused
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestAPersonWhoLeftIsOut`

#### Scenario: End employment: Restore
- **WHEN** the person is restored
- **THEN** the old password is refused, the new one works once and must be changed, and the person has no group
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestARestoredPersonStartsAgain`

#### Scenario: End employment: Refused
- **WHEN** an owner is ended, a person is ended twice, an active person is restored, a buyer is ended, and groups are set for an ended person
- **THEN** the calls fail with `FAILED_PRECONDITION` three times, `NOT_FOUND` and `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestEndAndRestoreAreRefusedOutOfOrder`

#### Scenario: End employment: From the page to the refused call
- **WHEN** the owner ends the employment of a signed-in member on the page
- **THEN** the old token answers HTTP 401 within 10 seconds, and the person cannot sign in
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_management.feature` `End employment: From the page to the refused call`

### Requirement: The owner gives a new one-time password

`ResetStaffPassword` SHALL set a new one-time password that must be changed at the next sign-in, void open password mails and codes, and revoke every session of the person. For the caller itself it SHALL be `FAILED_PRECONDITION`.

#### Scenario: New password: The old one ends
- **WHEN** the owner resets the password of a member with one session and an open reset mail
- **THEN** the session is revoked, the old password and the mail are refused, and the new one asks for a change
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestANewPasswordEndsTheOldOne`

#### Scenario: New password: On the page
- **WHEN** the owner resets it on the page of the person
- **THEN** the page shows the password once, and the member signs in with it
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_management.feature` `New password: On the page`

### Requirement: One active owner always remains

`SetOwner` with `owner` SHALL add the role `admin` to an account with the role `staff` that is active, does not wait for its deletion and has no role `seller` or `buyer`; without `owner` it SHALL take the role `admin` away and leave the role `staff`, and revoke the sessions. It SHALL lock every active owner by id before it decides, and SHALL refuse with `FAILED_PRECONDITION` when no other active owner would be left. An owner SHALL be allowed to step down while another one is active. `ListStaff` and `GetStaff` SHALL return owners too, with `is_owner`.

#### Scenario: Owner: A second one
- **WHEN** a member becomes an owner and signs in again
- **THEN** the token has the whole catalogue and `admin`, and the list shows both owners
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestAMemberBecomesAnOwner`

#### Scenario: Owner: The last one stays
- **WHEN** the only owner steps down
- **THEN** it fails with `FAILED_PRECONDITION` and nothing changes
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestTheLastOwnerStays`

#### Scenario: Owner: Two at the same time
- **WHEN** two owners take the role from each other at the same moment, 20 times
- **THEN** exactly one owner is left each time
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_owner_pg_test.go` `TestTwoOwnersCannotBothStepDown`

#### Scenario: Owner: Who cannot
- **WHEN** a buyer, a seller, an ended member and a member who waits for deletion are made owners
- **THEN** the calls fail with `NOT_FOUND` for the first two and `FAILED_PRECONDITION` for the others
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestOnlyActiveStaffBecomeOwners`

#### Scenario: Owner: An owner who also sells
- **WHEN** an owner with the role `seller` steps down while another owner is active
- **THEN** it fails with `FAILED_PRECONDITION`, because the role `staff` is never combined with `seller`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestAnOwnerWhoSellsCannotBecomeStaff`

### Requirement: Every change of the staff is audited first

`UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword` and `SetOwner` SHALL need `staff.manage` and write `staff_group.update`, `staff_group.archive`, `staff.end`, `staff.restore`, `staff.reset_password` and `staff.set_owner` before the commit. IF the audit write fails, THEN the call SHALL fail with `UNAVAILABLE` and change nothing. The entry of a group SHALL hold the added and removed permissions and the number of members; no entry SHALL hold a name, contact data or a password.

#### Scenario: Staff audit: Down
- **WHEN** the audit write fails for each of the six
- **THEN** each call is `UNAVAILABLE` and account, group, roles and sessions are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestAStaffChangeWithoutAuditChangesNothing`

#### Scenario: Staff audit: What it holds
- **WHEN** each of the six is called once
- **THEN** each entry has its target and the listed values, and no secret or contact data
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestStaffManagementEntriesHoldNoSecrets`

#### Scenario: Staff audit: Who may
- **WHEN** a voucher member and a token with `admin` without `staff.manage` call each of the seven RPCs
- **THEN** all are refused at the edge and in `identity`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_management_test.go` `TestStaffManagementIsForTheOwner`; `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`

### Requirement: Only an active owner changes the staff

Every call that changes staff or groups SHALL read the caller inside its transaction and SHALL refuse with `PERMISSION_DENIED` unless the caller has the role `admin` and the status `active`, whatever the token says. `SetOwner` SHALL lock the row of the caller together with the owners.

#### Scenario: Active owner: Stepped down
- **WHEN** an owner who stepped down calls each of the nine changes with the earlier token
- **THEN** each fails with `PERMISSION_DENIED` "only an active owner can do this", and nothing is changed or audited
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_owner_rights_test.go` `TestAnOwnerWhoSteppedDownCanChangeNothing`

#### Scenario: Active owner: Two remove each other
- **WHEN** two owners take the role from each other at the same moment, 10 times
- **THEN** one call works, the other fails with `PERMISSION_DENIED`, and exactly one owner is left
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_owner_rights_test.go` `TestTwoOwnersWhoRemoveEachOtherLeaveOne`

#### Scenario: Change a group: Two groups share members
- **WHEN** two groups that share 20 members, added in opposite order, are changed at the same moment, 40 times
- **THEN** every change succeeds without a deadlock
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_protect_pg_test.go` `TestTwoGroupsThatShareMembersChangeTogether`

#### Scenario: Owner: An account that shops
- **WHEN** an account with `staff` and `seller` or `buyer` is made an owner, and an owner with `buyer` steps down
- **THEN** each fails with `FAILED_PRECONDITION` and the roles are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_roles_test.go` `TestAnAccountThatShopsKeepsItsOwnerRole`

### Requirement: The rights on shops

The catalogue SHALL hold `shop.view` and `shop.suspend` (sensitive, needs `shop.view`) in the area `shop`. The roles buyer, seller, admin and staff and visitors SHALL carry `shop.read`; seller and admin SHALL carry `shop.write`; the role `labeler` SHALL carry neither. An account that is not active SHALL lose `shop.write`.

#### Scenario: Shop rights: Roles
- **WHEN** the scopes of each role and of a visitor are listed
- **THEN** they are as above, and the labeler does not get a second scope
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/shop_scopes_test.go` `TestTheScopesOfAShop`; `edge/gateway/internal/config/config_test.go` `TestVisitorsReadShops`

#### Scenario: Shop rights: A restricted seller
- **WHEN** a seller is restricted, suspended or has an unknown status
- **THEN** the token has no `shop.write` and no `listing.write`, and still has `shop.read`
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/shop_scopes_test.go` `TestARestrictedSellerCannotManageTheShop`

#### Scenario: Shop rights: A sensitive permission
- **WHEN** the owner ticks "Tạm dừng cửa hàng" for a group
- **THEN** the page asks for a confirmation and ticks "Xem cửa hàng" too
- **VERIFIED BY**: `apps/admin/src/features/staff/CreateGroupForm.test.tsx` `suspending a shop asks for a confirmation`
