## ADDED Requirements

### Requirement: The service chart can probe liveness on the liveness health service

The `infra/gitops/chart` value `probes.livenessService` SHALL default to the empty string. When `grpcPort` is greater than 0 and `probes.livenessService` is non-empty, the rendered gRPC `livenessProbe` SHALL carry `grpc.service` set to that value; the `readinessProbe` and `startupProbe` SHALL NOT carry `grpc.service` and SHALL keep probing the overall status. When the value is empty, the rendered container SHALL be identical to the one rendered before this change. An HTTP service (`healthPath`) SHALL be unaffected by the value. A service that adopts the SDK SHALL set `probes.livenessService: liveness` in its own values file; a service that has not adopted the SDK SHALL NOT set it.

#### Scenario: A gRPC service with the value set probes liveness by name
- **WHEN** `infra/gitops/chart` is rendered for `verification` (`grpcPort` 50064) with `--set probes.livenessService=liveness`
- **THEN** the container `livenessProbe` is a `grpc:` probe with `service: liveness`, and the `readinessProbe` and `startupProbe` have no `service` key
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`

#### Scenario: The default render matches the with-liveness golden
- **WHEN** `infra/gitops/chart` is rendered for `verification` with its service values and `--set migrate.enabled=false`
- **THEN** the output is byte-identical to the golden render `infra/gitops/tests/golden/verification.with-liveness.yaml`, and the liveness probe alone carries `service: liveness`
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_default_render_matches_the_with_liveness_golden`

#### Scenario: An HTTP service ignores the value
- **WHEN** `infra/gitops/chart` is rendered for `buyer` (`healthPath`, without `grpcPort`) with `--set probes.livenessService=liveness`
- **THEN** the container probes are `httpGet` probes and the rendered output contains no `service: liveness`
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_http_service_ignores_the_liveness_service_value`

## REMOVED Requirements

### Requirement: The shared service chart can probe liveness on the liveness health service

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `The service chart can probe liveness on the liveness health service`.
