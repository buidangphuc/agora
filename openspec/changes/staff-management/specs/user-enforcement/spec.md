## ADDED Requirements

### Requirement: The status of staff is set only by the staff service

`SetUserStatus` SHALL refuse a target with the role `staff` or `admin` with `FAILED_PRECONDITION`, decided under the lock of the user row. The users page SHALL show such a row without the form and with a link to the page of the person.

#### Scenario: Staff status: Refused
- **WHEN** an owner bans a staff member and another owner through `SetUserStatus`
- **THEN** both calls fail with `FAILED_PRECONDITION`, and status and sessions are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/staff_status_test.go` `TestSetUserStatusRefusesStaffAndOwners`

#### Scenario: Staff status: A new owner at the same moment
- **WHEN** a member is made an owner while a ban of the member runs
- **THEN** no banned owner exists
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_owner_pg_test.go` `TestABanAndANewOwnerDoNotMix`

#### Scenario: Staff status: The users page
- **WHEN** the users page has a buyer and a staff member
- **THEN** only the buyer has the form, the other a link to the page of the person
- **VERIFIED BY**: `apps/admin/src/features/admin/UsersView.test.tsx` `staff have a link and no form`

### Requirement: The time of a status change follows the commit order

The time of a status change SHALL be the later of the clock and one microsecond after the stored time of the last change, and `UserStatusChanged` SHALL carry the stored time.

#### Scenario: Status time: Never goes back
- **WHEN** the status of an account changes while the stored time of its last change is later than the clock
- **THEN** the change is stored and announced with a time later than the stored one
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_owner_rights_test.go` `TestAStaffStatusTimeFollowsTheOrderOfTheChanges`; `contexts/identity/identity/internal/store/status_time_pg_test.go` `TestAStatusTimeNeverGoesBack`
