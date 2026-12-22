@analytics @batch @recsys
Feature: The ALS training dataset is governed, point in time, and traceable from the model
  `python -m featurestore dataset` builds als_interactions@v1 from the Parquet exports of
  team-analytics as of AS_OF, into <offline dir>/datasets/als_interactions/v1 with a manifest. The
  recsys ALS job trains only from such a dataset and records it in the model's parameters.dataset.
  Both jobs run here as the real images on the stack network.
  (featurestore-datasets / governed-datasets)

  The scenarios share one batch of tracked activity (one seller with a listing, one buyer who views
  and favourites it, and one visitor who views anonymously and then logs in), created by the first
  scenario that runs, so the 300 s export cycle is waited out once.

  Scenario: A trained model names its dataset
    Given a new buyer "b1" has viewed "L1" twice and favourited it, and the export cycle has completed
    When the dataset is built and the recsys ALS job runs on it
    Then the model the job registered records als_interactions, version 1, the dataset's as_of and the file SHA-256 from its manifest
