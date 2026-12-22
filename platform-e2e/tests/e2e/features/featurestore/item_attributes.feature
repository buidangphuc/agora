@analytics @batch @integration
Feature: Listing attributes become item and user features
  team-analytics keeps each listing's category and price from listing.events and exports them as
  listing_sellers.parquet; `python -m featurestore materialize` turns them into item_attributes@v1
  (per listing) and user_preferences@v1 (per user), with the offline snapshot, versioned online keys
  and the parity gate of every other view. Runs here as the real job image on the stack network,
  against the real analytics export and, for the point-in-time, parity and input-guard scenarios,
  against synthetic inputs built inside the image. Needs the rebuilt team-analytics and
  platform-featurestore images. (featurestore-item-attributes / item-attributes)

  The real-stack scenarios share one batch of activity (one seller, three listings, one buyer),
  created by the first scenario that runs, so the export cycle (300 s locally) is waited out once.

  Scenario: A listing's category and price reach the listing export
    When a seller creates a listing with a category and a price and the next export cycle completes
    Then listing_sellers.parquet on the analytics volume has a row for that listing with that category_id and price

  Scenario: After replay every listing with a status event has its status in the export
    When the listing replay command runs over listing.events and the next export cycle completes
    Then listing_sellers.parquet has exactly one row per listing and each status equals the enum name of that listing's newest event

  Scenario: A listing's attributes become item features
    When a seller creates a listing with a category and a price, the export cycle completes, and the materialisation job runs
    Then the online features of that listing under item_attributes@v1 carry that category and price and the seller
