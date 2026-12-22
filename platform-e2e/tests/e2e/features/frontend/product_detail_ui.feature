@buyer
Feature: Product detail page - anatomy, real data, gallery, purchase, reviews, Q&A and shop card
  ui-phase-product-detail, beyond product_detail.feature: the page anatomy and token discipline,
  real data only, the image gallery, out-of-stock handling, reviews, Q&A, the shop card and the
  tracking hooks. Listings, reviews and shops are seeded through the gateway; every assertion is
  on the rendered page or on what the browser sent.

  # ── Anatomy ───────────────────────────────────────────────────────────
  Scenario: Desktop layout shows the header card above the sections
    Given a published listing with stock 12 and a buyer on its page at 1280px
    Then the page shows the breadcrumb, the gallery beside the info column, the shop card, the anchor nav and the three sections in that vertical order
    And exactly one h1 contains the listing title

  Scenario: A flash-sale listing shows the real discount
    Given a listing with an active flash-sale campaign
    When a visitor views that listing
    Then the strike-through shows the regular price, the price shows the campaign price and the discount badge is computed from them

  # ── Gallery ───────────────────────────────────────────────────────────
  Scenario: Clicking a thumbnail changes the stage without shifting layout
    Given a published listing with 4 images and a buyer on its page
    When the buyer clicks the third thumbnail
    Then the stage shows the third image and its bounding box is unchanged

  Scenario: The buy bar is visible at 375px and tracks the variant
    Given a published listing with variants and a buyer on its page at 375px
    When the buyer scrolls to the reviews section and selects the variant "256GB"
    Then the buy bar is visible with the price "150.000"
    When the buyer clicks Thêm vào giỏ in the buy bar
    Then a toast "Đã thêm 1 sản phẩm vào giỏ hàng" appears and the cart counter shows 1

  Scenario: The bar covers no content
    Given a published listing with variants and a buyer on its page at 375px
    When the buyer scrolls to the bottom of the page
    Then the last element of the page is fully visible above the buy bar

  Scenario: Submitting a review shows pending then success
    Given a published listing with stock 12 and a buyer with a completed order for the listing
    And the form submission is slowed down
    When the buyer picks 5 stars, types a comment and submits the review modal
    Then the submit button is pending and the modal controls are disabled
    And a success toast shows, the modal closes and the new review is listed
    And every listed review carries the verified purchase badge

  # ── Q&A ───────────────────────────────────────────────────────────────
  Scenario: Asking a question shows pending and a toast
    Given a published listing with stock 12 and a buyer on its page at 1280px
    And the form submission is slowed down
    When the buyer types a question and submits
    Then the submit button is pending, then a success toast appears, the textarea clears and the question is listed

  # ── Shop card ─────────────────────────────────────────────────────────
  Scenario: The shop card shows the real shop name
    Given a seller named "Cửa hàng Hoa Mai" with a published listing and a buyer on its page
    Then the PDP shop card shows "Cửa hàng Hoa Mai" and not "Shop #"
    When the buyer opens the shop
    Then the browser is on the seller's storefront and its header is the hero shop card
    And the storefront header shows "Cửa hàng Hoa Mai"

  # ── Not-found, loading, tracking ──────────────────────────────────────
  Scenario: An unknown listing renders Result 404
    When the visitor requests the unknown listing "does-not-exist"
    Then the response status is 404 and the Result offers "Về trang chủ" and "Tìm sản phẩm khác"

  Scenario: The page streams to the end whatever the description length
    Given one seller's published listings with descriptions of 1 to 40 characters
    When a visitor requests the product page of each of them
    Then every response completes with the whole document, including the Q&A section

  Scenario: The loading skeleton matches the final layout
    Given a published listing with stock 12 and a buyer on its page at 1280px
    When the buyer loads the listing over a throttled network
    Then the measured layout shift of the page is 0
