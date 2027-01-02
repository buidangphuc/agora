# admin-area-navigation Specification

## Purpose
Which pages the admin app has, in which area they stand, which permission opens each of them, where a person starts, and where old links lead.

## Requirements

### Requirement: One list of areas drives the admin app

`apps/admin/src/domain/areas.ts` SHALL list every page below `/admin` and `/label` with its area, path, label, whether it is in the menu, and the scope that opens it. The menu SHALL show, grouped by area, only pages that the scopes of the person open. The start page SHALL be the first of them in the order of the list; the owner starts at `/admin/cockpit` and a labeler at `/label`. Sign-in, `/`, `/admin` and the forced password change SHALL lead there. No page SHALL need `admin`.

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

### Requirement: The area "Đơn hàng" shows each page to its permission

The menu SHALL have the area "Đơn hàng" with "Đơn hàng" (`order.view`) and after it the area "Hoàn và trả" with "Việc cần xử lý" at `/admin/undos` (`return.view`, `refund.view` or `dispute.view`), "Yêu cầu trả hàng" at `/admin/returns` (`return.view`), "Hoàn tiền" at `/admin/payouts/refunds` (`refund.view`) and "Cờ COD" at `/admin/cod-flags` (`cod_flag.view`). A member SHALL see only the pages of the permissions held and SHALL start on the first of them. The group form SHALL offer the seven permissions under the area, SHALL mark `return.decide` as sensitive and SHALL tick the view permission along with the one that needs it.

#### Scenario: Order area: Menu and start
- **WHEN** a member holds `return.view` only, and another `order.view` and `cod_flag.view`
- **THEN** the first sees two items of "Hoàn và trả" and starts on the work page, the second sees one item in each of the two areas and starts on the orders
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `an order member sees the pages of the permissions held`

#### Scenario: Order area: A refused address
- **WHEN** a member with `return.view` only opens the address of an order
- **THEN** the page shows "Không có quyền" and no call reaches the gateway
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `refuses an order page without order.view`

#### Scenario: Order area: The group form
- **WHEN** the owner ticks `return.decide`
- **THEN** `return.view` is ticked along and the sensitive mark asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks return.view along and asks before return.decide`

#### Scenario: Order area: A member for disputes
- **WHEN** a member holds `dispute.view` only
- **THEN** the member sees "Khiếu nại" and "Việc cần xử lý" and no other item, starts on "Khiếu nại", and is refused at `/admin/returns`
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a customer care member gets the dispute page and the work page`

### Requirement: The area "Cửa hàng" belongs to the permission of shops

The menu SHALL have the area "Cửa hàng" with the page "Cửa hàng" at `/admin/shops` for holders of `shop.view`.

#### Scenario: Shop area: Menu and start
- **WHEN** a member holds `shop.view` only, and another `voucher.view` only
- **THEN** the first starts on `/admin/shops` and sees one item, and the second is refused there
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a shop member starts on the shops`

### Requirement: Documents and accounts have their own pages and rights

The menu SHALL have the area "Xác minh người bán" with "Hồ sơ xác minh" at `/admin/kyc` for `kyc.view`, and "Người dùng" at `/admin/users` for `user.view`. `/admin/cases?tab=kyc` SHALL redirect to `/admin/kyc` with its status and cursor, and `/admin/cases` SHALL no longer have the tab. On `/admin/kyc` the link to a file SHALL be drawn only with `kyc.open_document` and the decision only with `kyc.decide`; on `/admin/users` the actions only with `user.set_status`. Each server action SHALL ask for its permission before a call. A link from another page to a user SHALL be drawn only with `user.view`. The group form SHALL offer the five permissions, tick the view along and ask before a sensitive one.

#### Scenario: Document and account pages: Menu and start
- **WHEN** a member holds `kyc.view` only, and another `user.view` only
- **THEN** each sees one item and starts on it, and is refused on the page of the other
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a verification member and a user member see their own page`

#### Scenario: Document and account pages: The old tab
- **WHEN** a member with `kyc.view` only opens `/admin/cases?tab=kyc&status=REJECTED`
- **THEN** the member lands on `/admin/kyc?status=REJECTED`
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `leads the old document tab to its page`

#### Scenario: Document and account pages: View only
- **WHEN** members with only `kyc.view` and only `user.view` open their pages and call the actions
- **THEN** no file link, decision or status action is drawn, and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `draws files and decisions only with their permission`; `apps/admin/src/features/admin/Users.test.tsx` `draws the actions only with user.set_status`; `apps/admin/src/features/admin/kycActions.test.ts` `asks for the permission of each action`; `apps/admin/src/features/admin/userActions.test.ts` `asks for user.set_status`

#### Scenario: Document and account pages: The group form
- **WHEN** the owner ticks `kyc.open_document`
- **THEN** `kyc.view` is ticked along and the form asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks kyc.view along and asks before kyc.open_document`

### Requirement: Finance has its own pages and rights

The area "Tài chính" SHALL have "Yêu cầu rút tiền" at `/admin/payouts` for `payout.view`, "Tra cứu thanh toán" at `/admin/payments` for `payment.view`, "Ví người bán" at `/admin/wallets` and "Nợ của người bán" at `/admin/debts` for `wallet.view`, "Điều chỉnh ví" at `/admin/adjustments` for `wallet.adjust` and "Xu của người mua" at `/admin/xu` for `xu.view`, all in the menu. The voucher page SHALL no longer show or load the xu. The page of the refunds stands in the area "Hoàn và trả"; the tabs of the payout page SHALL still lead there and show only what the person may open. Decisions SHALL be drawn only with `payout.decide`, `refund.decide`, `payment.refund` and `wallet.adjust`, and each server action SHALL ask for its permission before a call. A link to a page SHALL be drawn only with the permission of that page. The group form SHALL offer the nine permissions, tick the view along and ask before a sensitive one.

#### Scenario: Finance pages: Menu and start
- **WHEN** five members hold one view permission each
- **THEN** each sees the items of the own permission and is refused on the pages of the others; the member with `wallet.view` sees the wallet and the debts, starts on the wallet and is refused on `/admin/adjustments`; the member with `refund.view` sees it in "Hoàn và trả" beside the work page and starts on that one
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `each finance member sees the pages of one permission`

#### Scenario: Finance pages: View only
- **WHEN** members with only `payout.view`, `refund.view`, `payment.view` and `wallet.view` open their pages and call the actions
- **THEN** no decision is drawn and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `draws no decision without payout.decide`; `apps/admin/src/features/admin/RefundsView.test.tsx` `draws no decision without refund.decide`; `apps/admin/src/features/admin/payoutActions.test.ts` `asks for payout.decide`; `apps/admin/src/features/admin/refundActions.test.ts` `asks for refund.decide`; `apps/admin/src/features/finance/goodwillActions.test.ts` `asks for payment.refund`; `apps/admin/src/app/admin/wallets/page.test.tsx` `draws no correction without wallet.adjust`; `apps/admin/src/features/finance/adjustmentActions.test.ts` `asks for wallet.adjust`

#### Scenario: Finance pages: The voucher page has no xu
- **WHEN** the owner opens `/admin/vouchers`
- **THEN** no xu is shown and `GetXuLiability` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/vouchers/page.test.tsx` `loads no xu`

#### Scenario: Finance pages: The group form
- **WHEN** the owner ticks `payment.refund`, and then `wallet.adjust`
- **THEN** `payment.view` and then `wallet.view` is ticked along, and the form asks for a confirmation each time
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks payment.view along and asks before payment.refund`, `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks wallet.view along and asks before wallet.adjust`

#### Scenario: Finance pages: The corrections
- **WHEN** a member with `wallet.view` and `wallet.adjust` opens the menu and `/admin/adjustments`
- **THEN** the menu has the wallet, the debts and the corrections in this order, the member starts on the wallet, and the page opens
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a member with wallet.adjust sees the corrections`

### Requirement: Moderation has three pages and one queue

The area "Kiểm duyệt" SHALL have "Kiểm duyệt tin đăng" at `/admin/listings` for `moderation.view`, "Báo cáo vi phạm" at `/admin/reports` for `report.view` and "Đánh giá" at `/admin/reviews` for `review.view`, all in the menu. The listing queue SHALL be shown on `/admin/listings` only. `/admin/cases` SHALL be no page of its own any more. An old link SHALL lead to the new page: `/admin/cases?tab=queue` with its cursor to `/admin/listings`, `/admin/cases?tab=reports` with its status and cursor to `/admin/reports`.

Decisions on a listing SHALL be drawn only with `moderation.decide`, also in the row of a report; the closing of a report only with `report.decide`; hiding and showing a review only with `review.hide`; the link from a report to the reviews of its listing only with `review.view`. Each server action SHALL ask for its permission before a call. The answers of the assistant in the listing queue SHALL be loaded and shown only with `eval.admin`. The group form SHALL offer the six permissions under "Kiểm duyệt" and tick the view along.

#### Scenario: Moderation pages: Menu and start
- **WHEN** three members hold one view permission each
- **THEN** each sees one item, starts on it, and is refused on the other two and on `/admin/cases`
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `each moderation member sees one page`

#### Scenario: Moderation pages: The old tabs
- **WHEN** `/admin/cases?tab=queue&cursor=c1` and `/admin/cases?tab=reports&status=ACTIONED&cursor=c2` are opened by members with the view permission of the new page
- **THEN** they land on `/admin/listings?cursor=c1` and `/admin/reports?status=ACTIONED&cursor=c2`
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `leads the old moderation tabs to their pages`

#### Scenario: Moderation pages: View only
- **WHEN** members with only `moderation.view`, `report.view` and `review.view` open their pages and call the actions
- **THEN** no decision is drawn and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `draws no decision without moderation.decide`; `apps/admin/src/features/admin/ReportsView.test.tsx` `draws each control only with its permission`; `apps/admin/src/features/admin/ReviewsView.test.tsx` `draws no hide or show without review.hide`; `apps/admin/src/features/admin/moderationActions.test.ts` `asks for moderation.decide`; `apps/admin/src/features/admin/reportActions.test.ts` `asks for report.decide`; `apps/admin/src/features/admin/reviewActions.test.ts` `asks for review.hide`

#### Scenario: Moderation pages: No answers of the assistant for a moderator
- **WHEN** a member with `moderation.view` and without `eval.admin` opens `/admin/listings`
- **THEN** `ListReviewItems` is not called and the queue shows the listings
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `loads the answers of the assistant only with eval.admin`

#### Scenario: Moderation pages: The group form
- **WHEN** the owner ticks `review.hide`
- **THEN** `review.view` is ticked along
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks review.view along with review.hide`

### Requirement: The menu is a side navigation with named groups

The admin app SHALL draw its menu with the shared side navigation, with each area as a visible named group, and SHALL mark the link of the longest matching path with `aria-current="page"`. The menu SHALL fold, and the server SHALL draw it folded when the cookie says so. The name of the person and the logout SHALL stay in the menu.

#### Scenario: Admin frames: The menu names its groups and marks the page
- **WHEN** the owner opens `/admin/payouts/refunds`
- **THEN** each area is a named group, and only "Hoàn tiền" is the current page
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `groups the menu under visible names`; `apps/admin/src/components/shell/AdminShell.test.tsx` `marks only the longest matching page as current`

#### Scenario: Admin frames: The folded menu stays folded
- **WHEN** a person who folded the menu opens a page
- **THEN** the server draws it folded, with the logout
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `draws the menu folded when the cookie says so`

#### Scenario: Admin frames: A page without its permission is not offered
- **WHEN** a member holds `voucher.view` only
- **THEN** the menu shows "Voucher sàn" and no other link or group
- **VERIFIED BY**: `apps/admin/src/components/shell/AdminShell.test.tsx` `offers no page without its permission`

### Requirement: Every page has the shared title

Every page below `/admin` and `/label` SHALL draw its title with the shared page header, and the admin app SHALL hold no hand-made `h1`. A page below `/admin` whose read fails SHALL keep its one title.

#### Scenario: Admin frames: Every page has the shared title
- **WHEN** a page of an area draws no shared header
- **THEN** the test fails and names the file
- **VERIFIED BY**: `apps/admin/src/app/pageHeaders.test.ts` `draws the shared page header on every page of the areas`; `apps/admin/src/app/failedReads.test.tsx` `keeps its one title`; `apps/admin/src/app/pageHeaders.test.ts` `leaves no hand-made h1 in the admin app`
