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
