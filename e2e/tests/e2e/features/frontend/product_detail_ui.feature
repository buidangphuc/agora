@buyer
Feature: Product detail page - layout, streaming, Q&A and the 404 status
  ui-phase-product-detail, beyond product_detail.feature: what only the running app and a real
  browser show. Listings are seeded through the gateway.

  Scenario: The bar covers no content
    Given a published listing with variants and a buyer on its page at 375px
    When the buyer scrolls to the bottom of the page
    Then the last element of the page is fully visible above the buy bar

  # ── Q&A ───────────────────────────────────────────────────────────────
  Scenario: Asking a question shows pending and a toast
    Given a published listing with stock 12 and a buyer on its page at 1280px
    And the form submission is slowed down
    When the buyer types a question and submits
    Then the submit button is pending, then a success toast appears, the textarea clears and the question is listed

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
