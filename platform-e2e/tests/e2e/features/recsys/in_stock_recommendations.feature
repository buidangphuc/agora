@recsys @recommendations @destructive
Feature: In-stock placements read live search stock (recs-in-stock-filter)
  Placements with `in_stock_only` (home_feed, similar_items, cart_cross_sell) keep a candidate only when its live
  search stock, read through team-search GetListingStock, is greater than 0. Every listing of the scenarios is a
  real published listing created through the gateway, so its stock reaches search through listing.events; the
  serving item collection and popular list are seeded with the listing ids and `in_stock=true`, and everything
  else is hidden and restored in teardown. A lookup that cannot be answered empties the placement (fail closed).

  Scenario: Stock sold out after indexing is dropped without a batch run
    Given a buyer is logged in
    And the global popular list holds four published listings of four sellers with stock 5 in search
    And Recommend for home_feed returns all four listings
    When the seller sells out one of them through the gateway and search shows its stock as 0
    And Recommend for home_feed is called again through the gateway
    Then the second response no longer contains that listing, still contains the other three and carries the same model version
