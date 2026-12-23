## MODIFIED Requirements

### Requirement: Local stack wires the erasure consumers

The local stack SHALL create the topics `identity.events.analytics.dlq`, `identity.events.recsys.dlq` and `identity.events.team-ai.dlq` from `platform-core/infra/topics.txt`, run each consumer with its own group and dead-letter topic, from compose or from the code default, and start the recsys erasure process as a long-running non-root service. With every service up, a `UserErased` on `identity.events` SHALL leave all three DLQs empty.

#### Scenario: AUE-33 End to end across the stores
- **WHEN** a `UserErased` for a seeded user is produced, then one Parquet export cycle and one `materialize` run complete
- **THEN** the warehouse, Parquet files, Redis (recs, nearline, featurestore, chat session) and Qdrant contain zero occurrences of the user id and the three DLQ topics have zero records
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/analytics/user_erasure_stores.feature` `AUE-33 End to end across the stores`

#### Scenario: AUE-34 A missing DLQ topic stops the consumer
- **WHEN** a consumer starts and its DLQ topic is absent
- **THEN** the topic-init job has created it before the consumer service becomes healthy, otherwise the service exits non-zero rather than running without a DLQ
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/analytics/user_erasure_stores.feature` `AUE-34 A missing DLQ topic stops the consumer`
