## ADDED Requirements

### Requirement: The GA4 relay keeps a record of whom it erased

The `ga4-relay` process SHALL keep a table `ga4_relay_erased(user_hmac, erased_at)` in its own DuckDB file, where `user_hmac = HMAC-SHA256(user_id, ERASURE_TOMBSTONE_SECRET)`. Erasing a user SHALL insert that row and delete the user's mapping in one transaction. Writing a mapping SHALL check the table, and no order of a mapping write and an erasure that run at the same time SHALL leave a mapping behind. The table SHALL hold no clear user id. On a cluster the secret SHALL come from a Secret and never from the manifest. An environment that deploys the relay SHALL generate it once and keep it, because a new secret would make the relay forget the users it erased; no environment does so today.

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

#### Scenario: AUE-51 The relay reads its tombstone secret from a Secret

- **WHEN** the relay manifest is read
- **THEN** the pod reads `ERASURE_TOMBSTONE_SECRET` from its Secret, and the manifest holds no value
- **VERIFIED BY**: `infra/gitops/tests/test_ga4_relay_manifests.py` `test_every_key_the_pod_reads_from_the_secret_is_declared_by_the_externalsecret`

## REMOVED Requirements

### Requirement: The GA4 relay remembers whom it erased

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `The GA4 relay keeps a record of whom it erased`.
