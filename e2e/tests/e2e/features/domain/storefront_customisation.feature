@shop @needsSeller
Feature: Storefront customisation
  As a seller
  I want to customise my storefront banner, featured listings, tagline and theme
  So that buyers see a branded shop without unsafe or foreign content

  Scenario: Banner from the upload bucket is saved
    Given the seller owns 6 published listings
    When the seller uploads a banner image through the image bucket
    And the seller saves the storefront with the uploaded banner
    Then the storefront API returns the uploaded banner url
    When the seller features the listings in the order "C,A,F,B,E,D"
    Then the storefront API returns the featured listings in the order "C,A,F,B,E,D"
