## MODIFIED Requirements

### Requirement: Dead-letter topics keep records for seven days

`infra/gitops/platform/infra/redpanda.yaml` SHALL create `analytics.events.dlq`, `listing.events.analytics.dlq`, `identity.events.dlq`, `identity.events.referral.dlq`, `logistics.events.notification.dlq`, `logistics.events.order.dlq` and `payment.events.notification.dlq` with `retention.ms=604800000` (7 days), applied on create and by an alter so that an existing topic converges. The local compose `redpanda-init` creates the same seven topics with the broker default retention; no retention is set locally because the local stack is disposable.

#### Scenario: The dead-letter topics have a seven-day retention

- **WHEN** `infra/gitops/platform/infra/redpanda.yaml` is read
- **THEN** the seven dead-letter topics above are each created with `retention.ms=604800000` and altered to the same value
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`

#### Scenario: A dead-letter topic without retention is rejected

- **WHEN** every topic in the dead-letter loop of `infra/gitops/platform/infra/redpanda.yaml` is checked for a `retention.ms` setting
- **THEN** the check fails naming any of the seven topics that has none, and passes when all seven carry `604800000`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`
