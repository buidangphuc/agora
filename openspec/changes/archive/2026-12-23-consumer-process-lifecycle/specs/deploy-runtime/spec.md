## MODIFIED Requirements

### Requirement: Raw manifests set ENV and gRPC probes

`platform/analytics/consumer.yaml`, `platform/analytics/ga4-relay.yaml` and `platform/search-indexer/indexer.yaml` SHALL set `ENV` to `local`, because `ENV` has no default. The `analytics` consumer and relay SHALL set `GRPC_PORT` to `50059` and SHALL use `grpc` readiness and `grpc` liveness on it, liveness with service `liveness`; the search indexer SHALL set `GRPC_PORT` to `50052` and SHALL use the same two probes on it; the relay SHALL expose no port 8085 and no `httpGet` probe. No raw manifest SHALL set `MOCK_DATA`, `GRPC_REFLECTION_ENABLED`, `KAFKA_ENABLED` or `GA4_EXPORT_SOURCE`.

#### Scenario: The raw manifest bases boot locally with ENV and GRPC_PORT

- **WHEN** `kustomize build` renders the base of `platform/analytics` and of `platform/search-indexer`
- **THEN** the analytics consumer and the ga4-relay have `ENV` "local" and `GRPC_PORT` "50059", and the indexer has `ENV` "local" and `GRPC_PORT` "50052"; a missing value fails the check
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_raw_manifest_bases_set_local_env_and_grpc_port`

#### Scenario: The relay is probed over gRPC

- **WHEN** `ga4-relay.yaml` is parsed
- **THEN** the relay container sets `GRPC_PORT` "50059", has gRPC readiness and liveness probes on 50059 with only liveness naming `liveness`, a `grpc` container port, and no `httpGet` probe, no port 8085 and no `GA4_RELAY_PROBE_PORT`
- **VERIFIED BY**: `platform-gitops/tests/test_ga4_relay_manifests.py` `test_relay_probes_are_grpc`; `platform-e2e/scripts/tests/test_gitops_ga4.py`

#### Scenario: The indexer is probed over gRPC
- **WHEN** `kustomize build` renders `platform/search-indexer`
- **THEN** the indexer container has one port `grpc` 50052 and gRPC readiness and liveness probes on it, and only liveness names the service `liveness`
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_indexer_is_probed_over_grpc`
