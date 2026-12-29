## ADDED Requirements

### Requirement: One list of areas drives the admin app

`apps/admin/src/domain/areas.ts` SHALL list every page below `/admin` and `/label` with its area, path, label, whether it is in the menu, and the scope that opens it. The menu SHALL show, grouped by area, only pages that the scopes of the person open. The start page SHALL be the first of them in the order of the list; the owner starts at `/admin/cockpit` and a labeler at `/label`. Sign-in, `/`, `/admin` and the forced password change SHALL lead there. Areas that have not moved SHALL need `admin`.

#### Scenario: Admin areas: The menu of a voucher member
- **WHEN** the shell is drawn for a token with `voucher.view` and `voucher.edit`
- **THEN** it shows "Voucher sàn" and no other item
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a voucher member sees one item`

#### Scenario: Admin areas: The menu of the owner
- **WHEN** the shell is drawn for the owner
- **THEN** it shows every item of before, and "Nhân viên" and "Nhóm quyền"
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `the owner sees every area`

#### Scenario: Admin areas: The start page
- **WHEN** a voucher member, a campaign member, a labeler and the owner sign in without a return address, and a voucher member finishes the forced password change
- **THEN** they land on `/admin/vouchers`, `/admin/campaigns`, `/label`, `/admin/cockpit` and `/admin/vouchers`
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `each person starts on the first page they may open`; `apps/admin/src/features/auth/changePasswordActions.test.ts` `a voucher member lands on the vouchers`

#### Scenario: Admin areas: No page is forgotten
- **WHEN** a `page.tsx` below `/admin` or `/label` is not in the list
- **THEN** the test fails and names the file
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `every page file is in the list`

### Requirement: A page and its actions open only with their permission

The middleware SHALL refuse a path below `/admin` or `/label` that the list does not know or whose scope the token lacks: with the page "Không có quyền" for a page and HTTP 403 for `/api/`. Pages and server actions SHALL ask through one function `requirePermission`. A person without any permission SHALL see "Tài khoản chưa được giao quyền". A control for a change SHALL NOT be drawn without its permission.

#### Scenario: Admin guard: A foreign area
- **WHEN** a voucher member opens `/admin/users`, `/admin/campaigns` and `/api/admin/metrics`, and a labeler opens `/admin/vouchers`
- **THEN** the pages lead to "Không có quyền" and the API answers HTTP 403
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `a foreign area is refused`

#### Scenario: Admin guard: An unknown path
- **WHEN** the owner opens `/admin/nothing`
- **THEN** it is refused
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `an unlisted path is refused`

#### Scenario: Admin guard: No permission
- **WHEN** a staff member without a group signs in
- **THEN** the page says "Tài khoản chưa được giao quyền" and offers only to sign out
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `a member without a group is told so`

#### Scenario: Admin guard: View only
- **WHEN** a member with `voucher.view` only opens the list and a voucher, and calls the actions to create, change, stop and delete
- **THEN** no control for a change is drawn, and each action answers "Không có quyền" without a call to the gateway
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherViewOnly.test.tsx` `a viewer sees no control`; `apps/admin/src/features/vouchers/actions.test.ts` `a viewer cannot change a voucher`

#### Scenario: Admin guard: The xu report
- **WHEN** a voucher member opens the voucher list
- **THEN** the card of the xu liability is neither drawn nor requested
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherViewOnly.test.tsx` `the voucher page draws and requests no xu`

### Requirement: The owner manages staff and groups on two pages

`/admin/staff` SHALL list the staff with groups, status and last sign-in, create a member and show the one-time password once, and change the groups of a member. `/admin/staff/groups` SHALL list the groups and create one from checkboxes by area. Ticking a permission SHALL tick its `view`; a sensitive permission SHALL ask for a confirmation. Taking a group away SHALL say that the person must sign in again.

#### Scenario: Staff pages: A group from checkboxes
- **WHEN** the owner ticks "Tạo và sửa voucher"
- **THEN** "Xem voucher" is ticked too, and the group is created with both
- **VERIFIED BY**: `apps/admin/src/features/staff/CreateGroupForm.test.tsx` `edit ticks view`

#### Scenario: Staff pages: The one-time password
- **WHEN** the owner creates a member
- **THEN** the password is shown once with the note to hand it over, and is not in the address or the list
- **VERIFIED BY**: `apps/admin/src/features/staff/CreateStaffForm.test.tsx` `shows the one-time password once`

#### Scenario: Staff pages: A refused call
- **WHEN** the gateway answers that the identifier or the name is taken
- **THEN** the message is beside the field and the typed values stay
- **VERIFIED BY**: `apps/admin/src/features/staff/CreateStaffForm.test.tsx` `a taken identifier is shown beside the field`; `apps/admin/src/features/staff/CreateGroupForm.test.tsx` `a taken name is shown beside the field`

#### Scenario: Staff pages: Other people
- **WHEN** a voucher member calls the server actions of both pages
- **THEN** each answers "Không có quyền" without a call to the gateway
- **VERIFIED BY**: `apps/admin/src/features/staff/actions.test.ts` `only the owner may call the actions`
