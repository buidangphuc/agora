@analytics @batch @integration
Feature: Impressions become labelled ranking rows
  `python -m featurestore dataset` builds rank_training@v1: one row per item impression, labelled from the click
  and add-to-cart events that carry the same impression_id. It runs here as the real job image: the first three
  scenarios against the real analytics export (one batch of beacons posted through the gateway edge, one export
  cycle waited out), the last against synthetic inputs built inside the image. Needs the rebuilt
  platform-featurestore image. (recsys-gbdt-trainer / governed-datasets)

  Scenario: A clicked impression becomes a positive training row
    When a buyer is shown listings in one recommendation row and clicks one of them with the same impressionId, the export cycle completes, and the dataset job runs
    Then rank_training@v1 has a row for that buyer, impression and listing with label 1
