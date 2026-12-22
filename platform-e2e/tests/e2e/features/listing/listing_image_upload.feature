@seller
Feature: Image upload URLs sign the content type from an allow-list
  GetImageUploadUrl accepts image/jpeg, image/png, image/webp and image/gif only, derives the
  object key extension from the content type and signs the content-type header, so storage
  refuses a PUT that sends another type.
  (listing-stock-and-tracking-integrity / listing-image-upload)

  Scenario: A PUT with another content type is refused by storage
    Given a seller "s1" with no listings
    When "s1" requests an image upload URL for "image/png" with the filename "a.png"
    And "s1" PUTs a PNG body to that URL with the content type "text/html"
    Then storage refuses the PUT with status 403
    And no object exists under the image key

  Scenario: A content type outside the list is refused
    Given a seller "s1" with no listings
    When "s1" requests image upload URLs for "image/svg+xml", "text/html" and an empty content type
    Then each request fails with "invalid_argument" and returns no upload URL
