## MODIFIED Requirements

### Requirement: Purchase actions give pending, disabled and toast feedback

`PurchasePanel` SHALL render a `QuantityPicker` (min 1, max = selected variant stock), `Thêm vào giỏ` and
`Mua ngay` as `Button`s. Both buttons SHALL be disabled when the selected stock is 0; while an add request is
pending both SHALL be disabled and the clicked one SHALL show `isLoading` with its width preserved. The add SHALL
be a Server Action returning `{ ok, error?, data? }` that calls `revalidatePath`; success SHALL show a success
toast and fire `trackEcommerce("add_to_cart")` once, failure SHALL show a message in place and re-enable the
buttons. `Mua ngay` SHALL add the selected variant and quantity and then navigate to `/checkout`. The add SHALL
use the selected variant id, not the first variant.

#### Scenario: Add to cart shows pending then success

- **WHEN** the buyer clicks `Thêm vào giỏ` with quantity 2 on an in-stock variant
- **THEN** both buttons are disabled with `aria-busy="true"` on the clicked one while the action runs, then a
  success toast "Đã thêm 2 sản phẩm vào giỏ hàng" appears, the buttons re-enable and the cart counter increases
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `is pending (both buttons disabled, clicked one busy) then shows a success toast and fires add_to_cart once`; `apps/buyer/src/components/shell/ConsumerShell.counter.test.tsx` `the cart link shows the cart's item count`; `e2e/tests/e2e/features/journeys/buyer_full_funnel_journey.feature` `Complete buyer full funnel journey from search to checkout and GA4 purchase`

#### Scenario: Add to cart failure is reported and recoverable

- **WHEN** the add action returns `{ ok: false, error: "..." }`
- **THEN** a message in place with that message appears, no `add_to_cart` event is fired, and both buttons are
  enabled again
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `reports a failure with an error toast, fires no event and re-enables the buttons`, `apps/buyer/src/features/cart/actions.test.ts` `returns the error message when the gateway throws`

#### Scenario: Quantity cannot exceed stock

- **WHEN** the selected variant has stock 3 and the buyer presses "+" four times
- **THEN** the `QuantityPicker` value is 3 and the "+" control is disabled
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `cannot exceed the stock of the selected variant`

#### Scenario: Buy now adds the selected variant then goes to checkout

- **WHEN** the buyer selects variant "256GB", sets quantity 1 and clicks `Mua ngay`
- **THEN** the cart contains that listing with the 256GB variant id and the browser navigates to `/checkout`
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `Cart selection: Mua ngay opens checkout with the new line only - buy now navigates with the added line id`

#### Scenario: Out of stock disables both actions

- **WHEN** the selected variant has stock 0
- **THEN** `Thêm vào giỏ` and `Mua ngay` are disabled, a warning `Alert` "Phân loại này đã hết hàng" is shown,
  and the `QuantityPicker` is disabled
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `an out-of-stock variant disables both actions, the picker, and warns`, `apps/buyer/src/features/listing/domain/pdp.test.ts` `keeps an explicitly requested out-of-stock variant`

### Requirement: Reviews use Rate, a URL filter and pagination

The "Đánh giá" section SHALL show the average with a read-only `Rate`, the count, the star breakdown as `Progress`
bars, and filter controls for All and 5..1 stars that write `?rating=`. The list SHALL show each review with an
`Avatar`, a read-only `Rate`, the comment, photos as `Image` (fixed 64px box, lazy), the "Đã mua hàng" `Tag` when
verified, and a helpful button. The list SHALL be paginated at 10 per page with a link-based `Pagination`
(`?rpage=`). Marking a review helpful SHALL be a Server Action with pending state and a message in place on failure.
"Viết đánh giá" SHALL open the review `Modal` whose rating input is `Rate`; submit shows pending, then a success
toast and the new review after `revalidatePath`, or an inline `Alert` on error.

#### Scenario: Filtering by stars is shareable

- **WHEN** the buyer clicks "4 Sao" in the reviews section
- **THEN** the URL contains `rating=4`, only 4-star reviews are listed, and reloading the URL shows the same list
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `asks the server for the ?rpage page and ?rating filter instead of all reviews`

#### Scenario: A filter with no matches shows Empty with a way out

- **WHEN** no 2-star review exists and the buyer opens `?rating=2`
- **THEN** an `Empty` "Không có đánh giá 2 sao" with a `Xem tất cả` action is shown, and that action removes
  `rating` from the URL
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `shows an Empty with a way out when no review matches the filter`

#### Scenario: Marking helpful is single-use and reports failure

- **WHEN** the buyer clicks `review-helpful` on a review and the action succeeds
- **THEN** the count increases by one and the button is disabled; if the action fails the count reverts and an
  message in place is shown
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewHelpfulButton.test.tsx` `bumps the count at once, takes the authoritative count and cannot be voted again`, `contexts/community/engagement/internal/engagement/review_test.go` `TestMarkHelpfulIdempotentPerUser`

#### Scenario: Reviews paginate at 10

- **WHEN** a listing has 23 reviews and the buyer opens `?rpage=3`
- **THEN** 3 reviews are listed and the `Pagination` marks page 3 as current
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `renders the served page of 23 reviews: page 3 lists 3 and marks page 3 current`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPostgresListReviewsStableOrderOnTimestampTies`

#### Scenario: Submitting a review shows pending then success

- **WHEN** the buyer picks 5 stars in the `Rate` input, types a comment and submits the review modal
- **THEN** the submit button shows `isLoading` and the modal controls are disabled, then a success toast shows,
  the modal closes and the new review appears in the list
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `goes pending -> success: loading submit, disabled controls, then toast, onSuccess and close`; `apps/buyer/src/features/review/ReviewList.test.tsx` `badges verified and unverified reviews`; `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewVerifiedStored`; `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `Review from a completed order still works`

### Requirement: Q&A uses core components with action feedback

The "Hỏi đáp" section SHALL list questions and answers (`Avatar`, "Shop" `Tag` on shop replies) and keep the
`data-testid` values `qa-item`, `qa-answer`, `qa-ask-form`, `qa-login-prompt`, `qa-empty` and `qa-answer-toggle`.
Asking and answering SHALL be Server Actions returning `{ ok, error?, data? }` with `revalidatePath`, a pending
`Button isLoading`, a disabled submit while the text is empty or pending, a success toast, and on failure an
message in place plus an inline `Alert`. A logged-out visitor SHALL see a login prompt linking to
`/login?returnUrl=/listing/<id>`. With no questions the section SHALL show an `Empty` with an ask action.

#### Scenario: Asking a question shows pending and a toast

- **WHEN** a logged-in buyer types a question and submits
- **THEN** the submit button shows `isLoading`, then a success toast appears, the textarea clears and the
  question is listed

#### Scenario: Empty submit is blocked

- **WHEN** the question textarea is empty
- **THEN** the submit button is disabled and no request is made
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/QA.test.tsx` `disables submit while the text is empty and makes no request`

#### Scenario: A guest is prompted to log in

- **WHEN** a logged-out visitor views the Q&A section
- **THEN** `qa-login-prompt` is shown with a link to `/login?returnUrl=/listing/<id>` and no ask form renders
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/QA.test.tsx` `prompts a guest to log in with a returnUrl and renders no ask form`

### Requirement: Mutation actions follow the Server Action contract

Every mutation on the PDP (add to cart, mark helpful, create review, ask question, answer question) SHALL be a
Server Action returning `{ ok: boolean; error?: string; data?: T }` and calling `revalidatePath` for the affected
route. The existing `message` field MAY remain as a deprecated alias in this phase. Components SHALL read
`error` for failure text.

#### Scenario: A failed action returns a structured error

- **WHEN** `askQuestionAction` is called and the gateway rejects it
- **THEN** it resolves to `{ ok: false, error: <non-empty string> }` and does not throw
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/actions.test.ts` `returns the error message when the gateway throws`, `apps/buyer/src/features/listing/qa/QA.test.tsx` `reports a failure with an inline Alert, keeping the text`

#### Scenario: A successful mutation revalidates the page

- **WHEN** `markReviewHelpfulAction` succeeds for listing `L`
- **THEN** it resolves to `{ ok: true }` and `revalidatePath` was called with `/listing/L`
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `returns the new count and revalidates the listing page`
