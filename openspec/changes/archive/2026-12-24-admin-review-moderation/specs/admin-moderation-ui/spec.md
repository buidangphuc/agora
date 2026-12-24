## ADDED Requirements

### Requirement: Admins read the reviews of a listing on /admin/reviews

The admin app SHALL have the page `/admin/reviews` and the menu item "Đánh giá". The page SHALL redirect a request without a session, or one the gateway answers with `Unauthenticated`, to login, SHALL render the `Result status="403"` titled "Cần tài khoản Quản trị" without the scope `admin`, and SHALL NOT call the gateway in either guard case. It SHALL offer a field for the listing id (`?listing=`) and a star filter (`?rating=`, 1 to 5, anything else means all) and SHALL call `ListReviews` only when a listing id is given, with 20 reviews per page (`?page=`, from 1; a page past the end shows the last page). A row SHALL show the public name of the author, the stars, the comment as text, a link per photo with an `http` or `https` address, whether the purchase is verified and the time in Vietnam. The page SHALL NOT show or log the reviewer id or the order id. Each report row of `/admin/cases` SHALL link to this page as "Xem đánh giá" with the reported listing id.

#### Scenario: Review moderation: The reviews of a listing are paged
- **WHEN** an admin opens `/admin/reviews?listing=l-1&rating=2&page=3` and 45 reviews match
- **THEN** `ListReviews` is asked for 20 reviews of `l-1` with 2 stars from the 41st on, and the page links keep the listing and the filter
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `asks for the 20 reviews of the page`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `links the other pages with the listing and the filter`

#### Scenario: Review moderation: A page past the end shows the last page
- **WHEN** the last review of page 3 was hidden and the page is read again
- **THEN** the last page that still has reviews is shown
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `reads the last page when the asked page is past the end`

#### Scenario: Review moderation: No listing id asks for one
- **WHEN** an admin opens `/admin/reviews`
- **THEN** the page asks for a listing id and `ListReviews` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `asks for a listing id before it reads anything`

#### Scenario: Review moderation: A listing without reviews
- **WHEN** no visible review matches
- **THEN** the page reads "Không có đánh giá nào."
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `says that a listing has no review`

#### Scenario: Review moderation: A failed list is not an empty list
- **WHEN** `ListReviews` fails with `Unavailable`
- **THEN** the page shows "Không tải được danh sách đánh giá. Vui lòng thử lại sau." and not the empty text
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `shows an error instead of an empty list when the list fails`

#### Scenario: Review moderation: Guests go to login
- **WHEN** a request without a session, or with an expired one, opens the page
- **THEN** it is redirected to login
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `sends a guest and an expired session to the login`

#### Scenario: Review moderation: A caller without the admin scope sees no review
- **WHEN** a signed-in user without the scope `admin` opens the page
- **THEN** the 403 result is shown and `ListReviews` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `reads no review without the admin scope`

#### Scenario: Review moderation: The reviewer id stays out of the page
- **WHEN** the gateway returns a review with a user id and an order id
- **THEN** neither is part of the data of the page
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `leaves out the reviewer id, the order id and unsafe photo addresses`

#### Scenario: Review moderation: A report leads to the reviews of its listing
- **WHEN** an admin sees a report on the listing `l-1`
- **THEN** the row has the link "Xem đánh giá" to `/admin/reviews?listing=l-1`
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `links the reviews of the reported listing`

### Requirement: Admins hide a review on /admin/reviews

Each review row SHALL have the button "Ẩn", which opens the dialog "Ẩn đánh giá". The dialog SHALL say that hiding cannot be undone and SHALL require a reason of 1 to 500 characters after trimming, checked in the dialog and again in the server action. Confirming SHALL call `HideReview` once, also after a double click. On success the dialog SHALL close, the toast "Đã ẩn đánh giá." SHALL show and the list SHALL be read again. On an error the dialog SHALL stay open with a text that is not the backend's, and the review SHALL stay in the list. The server action SHALL take no role from the client and SHALL NOT log the reason.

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
