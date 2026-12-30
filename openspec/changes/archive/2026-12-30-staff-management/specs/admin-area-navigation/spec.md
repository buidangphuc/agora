## ADDED Requirements

### Requirement: One page per person and per group

`/admin/staff/[userId]` SHALL show one person with groups, state and last sign-in, and offer: groups, new one-time password, end or restore employment, make or unmake an owner, and a link to the audit log filtered by this person as the target. `/admin/staff/groups/[groupId]` SHALL show permissions by area and offer to change and archive the group. Before a change that ends sessions the page SHALL say how many people must sign in again. An action that ends something SHALL ask for a confirmation. Buttons that the server would refuse SHALL NOT be drawn for the signed-in owner and for ended members.

#### Scenario: Person page: What is offered
- **WHEN** the page of an active member, an ended member, another owner and the signed-in owner is shown
- **THEN** the first offers all, the second only restoring, the third unmaking the owner and a new password, the last only stepping down
- **VERIFIED BY**: `apps/admin/src/features/staff/StaffDetailView.test.tsx` `offers only what the server accepts`

#### Scenario: Group page: Say who must sign in again
- **WHEN** a permission of a group with 3 members is unticked
- **THEN** the page says that 3 people must sign in again before it saves
- **VERIFIED BY**: `apps/admin/src/features/staff/EditGroupForm.test.tsx` `says how many people must sign in again`

#### Scenario: Group page: From the page to the smaller right
- **WHEN** the owner takes "Tạo và sửa voucher" from a group on the page
- **THEN** a member signs in again and sees the vouchers without a control
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/staff_management.feature` `Group page: From the page to the smaller right`

### Requirement: A group is not saved over the change of somebody else

Before saving a group the admin app SHALL read the groups again and SHALL change nothing when the group is gone or its permissions differ from the ones the page showed, or, when a right is taken away, its member count differs.

#### Scenario: Group page: Changed by somebody else
- **WHEN** the group is gone, has other permissions than the page showed, or has another member count when a right is taken away
- **THEN** the group is not saved and the page says "Nhóm vừa được người khác sửa. Hãy tải lại trang rồi thử lại."
- **VERIFIED BY**: `apps/admin/src/features/staff/actions.test.ts` `changes nothing when the group is not the one the form showed`; `apps/admin/src/features/staff/EditGroupForm.test.tsx` `shows that somebody else changed the group`
