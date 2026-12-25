## ADDED Requirements

### Requirement: Admins show a hidden review again on /admin/reviews
`/admin/reviews` SHALL have the views "Đang hiện" and "Đã ẩn" (`?view=hidden`) once a listing is chosen. "Đã ẩn" SHALL list the hidden reviews with the time and the reason of the hide, without a star filter. Each row SHALL have the button "Hiện lại", which opens the dialog "Hiện lại đánh giá" with a required reason of 1 to 500 characters, under the same rules as the hide dialog. On success the toast "Đã hiện lại đánh giá." SHALL show and the list SHALL be read again.

#### Scenario: Review moderation: An admin shows a hidden review again
- **WHEN** a listing has verified reviews of 5, 3 and 1 stars, and an admin hides the 1-star review and shows it again from "Đã ẩn"
- **THEN** the hidden view is empty, the product page shows the three reviews and the average 3.0 of 3, and the audit log holds one `review.unhide` event with the reason
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/review_moderation.feature` `Review moderation: An admin shows a hidden review again`

#### Scenario: Review moderation: The hidden view shows when and why
- **WHEN** an admin opens `?view=hidden` for a listing
- **THEN** the hidden reviews are listed with time and reason, "Hiện lại" replaces "Ẩn", and the page links keep the view
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `lists the hidden reviews with the time and the reason`, `apps/admin/src/app/admin/reviews/page.test.tsx` `reads the hidden reviews in the hidden view`

#### Scenario: Review moderation: Showing again needs a reason
- **WHEN** the reason is empty or has 501 characters
- **THEN** the dialog shows "Vui lòng nhập lý do hiện lại." or "Lý do hiện lại tối đa 500 ký tự." and no call is made
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `does not show a review again without a reason`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses to show again without a valid reason`

#### Scenario: Review moderation: A failed or forbidden unhide keeps the review hidden
- **WHEN** the caller has no admin scope, or the gateway refuses or is down
- **THEN** the action answers with its own text, does not log the reason, and the dialog stays open
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `answers a failed unhide with its own text`

## MODIFIED Requirements

### Requirement: Admins hide a review on /admin/reviews

Each review row SHALL have the button "Ẩn", which opens the dialog "Ẩn đánh giá". The dialog SHALL say that the review can be shown again under "Đã ẩn" and SHALL require a reason of 1 to 500 characters after trimming, checked in the dialog and again in the server action. Confirming SHALL call `HideReview` once, also after a double click. On success the dialog SHALL close, the toast "Đã ẩn đánh giá." SHALL show and the list SHALL be read again. On an error the dialog SHALL stay open with a text that is not the backend's, and the review SHALL stay in the list. The server action SHALL take no role from the client and SHALL NOT log the reason.

#### Scenario: Review moderation: An admin hides a review of a reported listing
- **WHEN** a listing with verified reviews of 5, 3 and 1 stars is reported, and an admin follows "Xem đánh giá" from the report and hides the 1-star review with the reason "Spam quảng cáo"
- **THEN** the review leaves the admin list without a reload, the reviews API no longer returns it, the product page shows the other two reviews and the average 4.0 of 2, and the audit log holds one `review.hide` event with the admin, the reason and the listing
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/review_moderation.feature` `Review moderation: An admin hides a review of a reported listing`

#### Scenario: Review moderation: The hide dialog needs a reason
- **WHEN** an admin confirms the dialog with a reason that is empty or only spaces
- **THEN** the dialog shows "Vui lòng nhập lý do ẩn." and no request is sent; the server action refuses the same reason without a gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `does not hide without a reason`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: The reason has at most 500 characters
- **WHEN** the reason has 500 characters, and then 501
- **THEN** the first is sent and the second shows "Lý do ẩn tối đa 500 ký tự." without a request
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `sends 500 characters and refuses 501`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: A double click hides once
- **WHEN** an admin confirms twice while the call is in flight
- **THEN** one request is sent, and the dialog cannot be closed until it ends
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `sends one request while pending`

#### Scenario: Review moderation: A failed hide keeps the dialog open
- **WHEN** the gateway answers `NotFound`, `PermissionDenied` or `Unavailable` (the audit log is down)
- **THEN** the dialog stays open with "Đánh giá không còn tồn tại.", "Bạn không có quyền thực hiện thao tác này." or "Chưa ẩn được đánh giá. Vui lòng thử lại sau."
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `shows its own text when the gateway answers %s`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `keeps the dialog open with the error and the reason`

#### Scenario: Review moderation: A forged hide is refused before the gateway
- **WHEN** the server action runs without a session, or without the scope `admin`
- **THEN** it redirects to login, or answers "Bạn không có quyền thực hiện thao tác này.", and `HideReview` is not called
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a caller without the admin scope`, `apps/admin/src/features/admin/reviewActions.test.ts` `sends a guest and an expired session to the login`

#### Scenario: Review moderation: The reason is not logged
- **WHEN** a hide succeeds or fails
- **THEN** the reason is in no console output
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `does not log the reason`
