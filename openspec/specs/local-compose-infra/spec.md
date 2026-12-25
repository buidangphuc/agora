# local-compose-infra Specification

## Purpose
The local compose infra stack (`infra/compose/infra.yaml` and the root compose files) reports real health and pulls only pinned third-party images, so dependents can wait on `service_healthy`.

## Requirements

### Requirement: Infra healthchecks run in the image's shell

A compose healthcheck SHALL NOT use `CMD-SHELL` with a `/dev/tcp` probe, because `CMD-SHELL` runs `/bin/sh`, which on
the images used here has no `/dev/tcp`; such a probe uses `CMD` with `bash -c`. A service that waits on qdrant in the
root compose SHALL use `condition: service_healthy`.

#### Scenario: No healthcheck probes /dev/tcp through sh

- **WHEN** the healthchecks of the compose files are read
- **THEN** none uses `CMD-SHELL` with `/dev/tcp`, and the qdrant healthcheck is `CMD` with `bash`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_no_healthcheck_probes_dev_tcp_through_sh`

#### Scenario: The qdrant dependency waits for health

- **WHEN** the depends_on of the root compose services is read
- **THEN** every map-form dependency on qdrant has `condition: service_healthy`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_every_map_form_qdrant_dependency_waits_for_health`

### Requirement: Compose third-party images are pinned

Every image in `infra/compose/infra.yaml` SHALL carry an explicit tag other than `latest`, and none SHALL
be `minio/mc`, which is no longer published. Exceptions SHALL be listed by name in the test.

#### Scenario: No compose infra image floats on latest

- **WHEN** the images of infra/compose/infra.yaml are read
- **THEN** each has a tag that is not `latest` (known exceptions: none), and `minio-init` runs `bitnamilegacy/minio-client`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_no_infra_image_floats_on_latest`

### Requirement: Search uses the model server on the plain local stack

`infra/compose/services.yaml` SHALL give `search` and `search-indexer` the address of `modelserve` and SHALL start both after it is healthy, so a
listing created on the plain stack gets an embedding. `e2e/compose/standing.yaml` SHALL NOT repeat either setting.

#### Scenario: The plain stack gives search the model server
- **WHEN** the compose file is read
- **THEN** `search` and `search-indexer` have `MODEL_SERVER_URL=http://modelserve:8100` and wait for `modelserve` to be healthy, and `standing.yaml` repeats neither
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_search_uses_the_model_server_of_the_plain_stack`
