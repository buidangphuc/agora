## ADDED Requirements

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
