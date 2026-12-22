@analytics @integration
Feature: A UserErased event purges the user from the analytics warehouse
  team-analytics consumes `identity.events` in its own consumer group and, for a
  `platform.identity.v1.UserErased`, re-keys the user's rows in tracking_events, order_facts,
  engagement_facts and listing_sellers to a random `erased:<32 hex>` pseudonym, deletes favourite and
  follow facts, and keeps a keyed tombstone so late events are re-keyed on ingest. Poison records go to
  `identity.events.analytics.dlq`. Users are real registered accounts; rows are seeded through the
  gateway and observed in read-only copies of the DuckDB warehouse, the broker and the gateway's
  GetSellerFunnel RPC (GetPlatformOrderSummary is not routed by the gateway, so GMV is computed from order_facts). The consumer group defaults to
  team-analytics.erasure (ANALYTICS_ERASURE_GROUP overrides it).
  (analytics-user-erasure / analytics-warehouse-erasure)

  Scenario: AUE-1 A UserErased event purges the user
    Given a seller "S" with listings "L1", "L2" and "L3"
    And a buyer "U"
    And "U" has 5 tracking views of "L1" in the warehouse
    And "U" has a paid order of "L1", "L2" and "L3" in the warehouse
    And "U" has a favourite of "L1" in the warehouse
    When a UserErased event for "U" is produced
    Then within 60 seconds no warehouse table contains the id of "U"
    And the analytics erasure consumer group has no lag

  Scenario: AUE-14 Exported files are clean after one cycle
    Given a seller "S" with listings "L1", "L2" and "L3"
    And a buyer "U"
    And "U" has 5 tracking views of "L1" under anonymous ids "A1" and "A2", each also used by 0 anonymous views before login
    And the Parquet export files contain the id of "U"
    When a UserErased event for "U" is produced
    Then after one export cycle a scan of the Parquet files for the id of "U", "A1" and "A2" finds zero matches

  Scenario: AUE-36 A forged event for another user does not touch unrelated rows
    Given a seller "S" with listings "L1", "L2" and "L3"
    And a buyer "V"
    And "V" has 5 tracking views of "L1" in the warehouse
    And the tracking rows of "V" are recorded
    When a UserErased event naming the id of "V" without its last character is produced
    Then the analytics erasure consumer group has no lag
    And the tracking rows of "V" are identical to the recorded ones
