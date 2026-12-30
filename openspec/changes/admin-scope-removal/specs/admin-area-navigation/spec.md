## MODIFIED Requirements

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
