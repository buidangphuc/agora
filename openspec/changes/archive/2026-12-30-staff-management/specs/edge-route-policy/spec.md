## ADDED Requirements

### Requirement: The new staff procedures are gated on staff.manage at the edge

The edge SHALL route `GetStaff`, `UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword` and `SetOwner` and SHALL refuse a caller without `staff.manage`. The six changes SHALL be sent to `identity` once and never retried.

#### Scenario: Staff edge: Gated and sent once
- **WHEN** each procedure is called by a voucher member and by the owner while `identity` is down
- **THEN** the first gets HTTP 403 with no upstream call, the second exactly one call for each change
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`; `edge/gateway/internal/edge/write_once_test.go` `TestStaffChangesAreSentOnce`
