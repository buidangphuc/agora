## ADDED Requirements

### Requirement: The GA4 relay remembers whom it erased

The `ga4-relay` process SHALL keep a table `ga4_relay_erased(user_hmac, erased_at)` in its own DuckDB file, where `user_hmac = HMAC-SHA256(user_id, ERASURE_TOMBSTONE_SECRET)`. Erasing a user SHALL insert that row and delete the user's mapping in one transaction. Writing a mapping SHALL check the table, and no order of a mapping write and an erasure that run at the same time SHALL leave a mapping behind. The table SHALL hold no clear user id. On the cluster the secret SHALL come from Vault, and a new run of the Vault seed SHALL keep it, because a new secret would make the relay forget the users it erased.

#### Scenario: AUE-48 Erasure and a mapping write at the same time leave no mapping
- **WHEN** the erasure of U and a mapping write for U run at the same time, many times
- **THEN** after both have finished there is never a mapping of U
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/tombstone_test.go` `TestConcurrentPutAndEraseLeaveNoMapping`

#### Scenario: AUE-49 The tombstone survives a restart and holds no clear id
- **WHEN** U is erased, the store is closed and opened again, and a mapping for U is written
- **THEN** U has no mapping, and the tombstone row does not contain U's id and depends on the secret
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/tombstone_test.go` `TestTombstoneSurvivesReopenAndHoldsNoClearID`

#### Scenario: AUE-50 A late event through Kafka does not bring an erased buyer back
- **WHEN** the relay has consumed the `UserErased` of a buyer, and then a consented tracking event and a paid order of that buyer arrive
- **THEN** the relay sends 0 requests to GA4
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/relay_test.go` `TestLateConsentedEventOfErasedBuyerSendsNothing`

#### Scenario: AUE-51 The relay gets its tombstone secret from Vault
- **WHEN** the relay manifest is read, and the Vault seed runs once on an empty store and once with a stored secret
- **THEN** the pod reads `ERASURE_TOMBSTONE_SECRET` from its secret, the first run writes a random value and the second run keeps the stored one
- **VERIFIED BY**: `infra/gitops/tests/test_ga4_relay_manifests.py` `test_the_tombstone_secret_is_random_and_survives_the_next_seed`
