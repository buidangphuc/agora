@seller
Feature: Listing image upload
  A seller announces the type and the size of an image, uploads it to the signed URL and the image is
  public. The size is part of the signature, so storage refuses any other length.

  Scenario: Image upload: Only the announced size is stored
    Given a seller with an upload URL for a small image
    When the seller uploads a longer file to that URL
    Then storage refuses the upload
    When the seller uploads the announced image to that URL
    Then the image is served at its public URL
    And the seller gets no upload URL for an 11 MB image
