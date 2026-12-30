# review-ui Specification

## Purpose
The frontend routes review writing through completed orders, and labels verified and legacy reviews honestly.

## Requirements

### Requirement: The PDP has no review entry point, only a hint to the orders page

`ReviewSection` and the empty state of `ReviewList` SHALL NOT render a "Viết đánh giá" button (`data-testid="write-review"`) for any viewer. They SHALL render a hint with a link to `/account/orders`. `WriteReviewButton` SHALL be removed. The "Đánh giá" button on a completed order item (`OrderActions` `ReviewButton`) SHALL remain the only review entry and SHALL always pass the order id to `ReviewModal`.

#### Scenario: Signed-in buyer sees the hint, not the button
- **WHEN** a signed-in buyer opens a PDP that has reviews
- **THEN** the reviews section contains zero elements with `data-testid="write-review"` and zero buttons named "Viết đánh giá"
- **AND** it contains a link to `/account/orders` inside a hint that begins "Để đánh giá, hãy vào"
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewSection.test.tsx` `renders the orders hint and no write button`

#### Scenario: The empty state shows the hint instead of the write button
- **WHEN** a PDP with zero reviews and no star filter is rendered for a signed-in buyer and for a guest
- **THEN** the "Chưa có đánh giá nào" empty state shows the same hint link to `/account/orders` in both cases and no "Viết đánh giá" button
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `empty state links to orders for buyer and guest`

#### Scenario: Following the hint reaches the orders page
- **WHEN** a signed-in buyer clicks the hint link on a PDP
- **THEN** the browser lands on `/account/orders`
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewSection.test.tsx` `renders the orders hint and no write button`

#### Scenario: Review from a completed order still works
- **WHEN** a buyer with a completed order containing the listing clicks "Đánh giá" on that item at `/account/orders`, picks 5 stars, types a comment and submits
- **THEN** a success toast "Đánh giá sản phẩm thành công!" shows, the modal closes, and the PDP lists the review with the "✓ Đã mua hàng" badge
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `Review from a completed order still works`

#### Scenario: A guest following the hint is sent to login, not to a review form
- **WHEN** a guest clicks the hint link on a PDP
- **THEN** the guest is redirected to `/login` (the orders page guard), no review modal opens and no CreateReview call is made
- **AND** if a guest's session has expired and CreateReview is called, the gateway answers `Unauthenticated` and the action shows "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại."
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewSection.test.tsx` `renders the orders hint and no write button`; `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `redirects a guest to /login`; `apps/buyer/src/features/review/actions.test.ts` `maps Unauthenticated on create`

### Requirement: Review submission errors are shown in Vietnamese

`createReviewAction` SHALL reject an empty `orderId` locally without a gateway call, and SHALL map gateway `ConnectError` codes to these messages, returning `fail(message)`: `AlreadyExists` to "Bạn đã đánh giá sản phẩm này cho đơn hàng này."; `FailedPrecondition` to "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn."; `Unavailable` to "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau."; `InvalidArgument` and an empty `orderId` to "Vui lòng đánh giá từ trang Đơn hàng của tôi."; `Unauthenticated` to "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại."; any other error to "Gửi đánh giá thất bại.". The raw gateway message SHALL NOT be shown. On failure `ReviewModal` SHALL stay open with the message in its inline `Alert` and the form content intact.

#### Scenario: Second review for the same order and listing
- **WHEN** the gateway answers `AlreadyExists` to CreateReview
- **THEN** the action returns `{ ok: false, error: "Bạn đã đánh giá sản phẩm này cho đơn hàng này." }` and no revalidation happens
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `maps AlreadyExists`

#### Scenario: Ineligible order
- **WHEN** the gateway answers `FailedPrecondition`
- **THEN** the action returns the error "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn."
- **VERIFIED BY**: `actions.test.ts` `maps FailedPrecondition`

#### Scenario: order unavailable
- **WHEN** the gateway answers `Unavailable`
- **THEN** the action returns the error "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau." and the modal keeps the typed comment
- **VERIFIED BY**: `actions.test.ts` `maps Unavailable`; `apps/buyer/src/features/review/ReviewModal.test.tsx` `keeps the modal open and the comment on error`

#### Scenario: Empty order id never reaches the gateway
- **WHEN** `createReviewAction` is called with `orderId` of `undefined` or `""`
- **THEN** it returns the error "Vui lòng đánh giá từ trang Đơn hàng của tôi." and the gateway client is not called
- **VERIFIED BY**: `actions.test.ts` `rejects an empty order id locally`

#### Scenario: Unknown failures hide technical detail
- **WHEN** the gateway call throws a non-Connect error with message "ECONNRESET" or a Connect error with another code
- **THEN** the action returns the error "Gửi đánh giá thất bại." and the raw message is absent from the result
- **VERIFIED BY**: `actions.test.ts` `falls back to a generic message`

#### Scenario: Duplicate review shown end to end
- **WHEN** a buyer submits a second review for the same item of the same completed order from `/account/orders`
- **THEN** the modal shows "Bạn đã đánh giá sản phẩm này cho đơn hàng này." and stays open
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `keeps the modal open and the comment on error`, `apps/buyer/src/features/review/actions.test.ts` `maps AlreadyExists`, `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewDuplicateAlreadyExists`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGCreateReviewDuplicateOrderListing`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGCreateReviewConcurrentDuplicates`

### Requirement: Verified and legacy reviews are labelled honestly

`ReviewItem` SHALL show "✓ Đã mua hàng" (`data-testid="verified-purchase"`) when `verifiedPurchase` is true and "Chưa xác minh mua hàng" (`data-testid="unverified-purchase"`) when it is false; exactly one of the two per review. The summary box SHALL read "từ {N} đánh giá đã mua hàng" where N is `summary.reviewCount`, and SHALL keep "Chưa có đánh giá" when N is 0.

#### Scenario: Legacy review carries the unverified badge
- **WHEN** the list renders three reviews, two verified and one with `verifiedPurchase=false`
- **THEN** two items contain "✓ Đã mua hàng", one item contains "Chưa xác minh mua hàng", and no item contains both
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `badges verified and unverified reviews`

#### Scenario: Rating label counts verified purchases
- **WHEN** the summary has `reviewCount` 2 and `averageRating` 4.0
- **THEN** the summary box shows "4.0" and "từ 2 đánh giá đã mua hàng", and no text of the old form "2 đánh giá" without the suffix
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewSection.test.tsx` `labels the count as verified purchases`

#### Scenario: No reviews keeps the empty summary
- **WHEN** the summary has `reviewCount` 0
- **THEN** the box shows "Chưa có đánh giá" and no "từ 0 đánh giá đã mua hàng"
- **VERIFIED BY**: `ReviewSection.test.tsx` `keeps the empty summary text`

#### Scenario: Stars exclude the legacy review end to end
- **WHEN** a PDP has 2 verified reviews (5 and 3 stars) and 1 legacy unverified 1-star review
- **THEN** the summary shows "4.0" and "từ 2 đánh giá đã mua hàng", the list shows 3 reviews, and exactly one carries "Chưa xác minh mua hàng"
- **VERIFIED BY**: `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGRatingSummaryVerifiedOnly`; `apps/buyer/src/features/review/ReviewSection.test.tsx` `labels the count as verified purchases`; `apps/buyer/src/features/review/ReviewList.test.tsx` `badges verified and unverified reviews`

### Requirement: Existing UI e2e features seed reviews through completed orders

UI e2e features under `e2e/tests/e2e/features/frontend/` SHALL create reviews only through the shared completed-order fixture (a verified review tied to a completed order), and SHALL NOT call CreateReview without an `order_id`. The scenario "Review from a completed order still works" SHALL submit from `/account/orders` instead of from the PDP. The fixture file is owned by engagement-review-integrity and SHALL NOT be edited by this slice.

#### Scenario: Seeded reviews are verified
- **WHEN** a UI scenario under `e2e/tests/e2e/features/frontend/` seeds reviews
- **THEN** every seeded review is created with a completed order and the PDP shows "✓ Đã mua hàng" on it
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `renders the served page of 23 reviews: page 3 lists 3 and marks page 3 current`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPostgresListReviewsStableOrderOnTimestampTies`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGListReviewsPagesNewestFirst`

#### Scenario: Submit-review scenario runs from the orders page
- **WHEN** a buyer with a completed order opens `/account/orders` with the form submission slowed, clicks "Đánh giá", picks 5 stars, types a comment and submits
- **THEN** the submit button is pending (`aria-busy="true"`) and the modal controls are disabled, then a success toast shows, the modal closes and the PDP lists the review
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `goes pending -> success: loading submit, disabled controls, then toast, onSuccess and close`; `apps/buyer/src/features/review/ReviewList.test.tsx` `badges verified and unverified reviews`; `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewVerifiedStored`; `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `Review from a completed order still works`

#### Scenario: A foreign or ineligible order is shown as a clear error
- **WHEN** the gateway answers `FailedPrecondition` to a review submitted from the modal (the UI only offers the buyer's own completed orders; foreign orders are covered at API level by engagement-review-integrity)
- **THEN** the modal shows "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn." and stays open
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `shows the ineligible-order message`

#### Scenario: Seeded reviews belong to the buyer who owns the order
- **WHEN** the seeding Givens create a review through `completed_order_for` and `seed_verified_review`
- **THEN** the review author is the buyer who owns the completed order, never another user, so no seeding step relies on a foreign order being accepted
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `returns the new count and revalidates the listing page`

### Requirement: The buyer app has no review moderation control

The buyer app SHALL NOT render a control that hides a review and SHALL NOT call `EngagementService.HideReview`, for any viewer, including a session that carries the scope `admin`. Reviews are moderated in the admin app.

#### Scenario: Review moderation: The product page has no hide control for an admin session
- **WHEN** a session with the scope `admin` opens the product page of a listing with 3 reviews
- **THEN** the 3 reviews are listed without a hide control: no button "Ẩn" and no element with `data-testid="hide-review"`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `lists the reviews without a hide control for an admin session`

### Requirement: The product page shows the reply of the shop
A review with a reply SHALL show it under the comment as "Phản hồi của shop" with its date, as plain text. A review without a reply SHALL show nothing in its place.

#### Scenario: Seller reply: The product page shows the reply
- **WHEN** a buyer has reviewed a completed order and the seller replies on the reviews page of the listing
- **THEN** the product page shows the reply under the review, the seller page offers no second reply, and a reply with a phone number was refused before
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/review_reply.feature` `Seller reply: The product page shows the reply`

#### Scenario: Markup in a reply is shown as text
- **WHEN** a reply holds markup, and another review has no reply
- **THEN** the markup is shown as text, and the other review has no reply block
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `shows the reply of the shop as text`

### Requirement: Sellers read and answer the reviews of a listing
`/seller/{id}/reviews` SHALL list the visible reviews of one listing of the seller, newest first, 10 per page, each with its reply or a form for one. The form SHALL say that a reply cannot be changed later. Only the seller who owns the listing SHALL see the page. The product table SHALL link to it.

#### Scenario: The seller answers a review
- **WHEN** a seller opens the page and sends a reply
- **THEN** the action trims it, calls the gateway once and reads the page again; a review that has a reply shows it without a form
- **VERIFIED BY**: `apps/seller/src/features/reviews/ReviewReplyForm.test.tsx` `sends one trimmed reply`, `apps/seller/src/app/seller/[id]/reviews/page.test.tsx` `lists the reviews with a reply or a form`

#### Scenario: A refused reply is explained
- **WHEN** the gateway refuses the text, the reply exists already, or the call fails
- **THEN** the form stays open with a Vietnamese text for each case and keeps what was typed
- **VERIFIED BY**: `apps/seller/src/features/reviews/actions.test.ts` `explains each refusal`

#### Scenario: Another seller gets no page
- **WHEN** the listing belongs to another seller, or the caller has no seller scope
- **THEN** no review is read and no form is shown; a guest is sent to the login
- **VERIFIED BY**: `apps/seller/src/app/seller/[id]/reviews/page.test.tsx` `reads no review for another seller`

### Requirement: The review dialog says what is refused and that a review is final
The review dialog SHALL say before sending that a review cannot be changed later. When the review is refused for its text, the dialog SHALL stay open with the text "Đánh giá không được chứa số điện thoại, đường link, email hoặc từ ngữ thô tục." and SHALL keep what was typed.

#### Scenario: The dialog says that a review is final
- **WHEN** a buyer opens the review dialog
- **THEN** it shows "Sau khi gửi, bạn không thể sửa đánh giá."
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `says before sending that a review cannot be changed`

#### Scenario: A refused text is explained
- **WHEN** the gateway answers `InvalidArgument` with the reason `REVIEW_TEXT_REFUSED`, or `InvalidArgument` without a reason
- **THEN** the action answers with the text about contact details, or with the hint to the orders page as before
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `explains a refused review text`
