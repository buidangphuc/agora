## ADDED Requirements

### Requirement: A plain compose up is complete on its own

`docker compose up -d --build` with no other flag SHALL start the whole platform. Every `:local` image that a service without a profile uses SHALL be built by a service without a profile, and such a service SHALL depend only on services without a profile. Kafka UI, Jaeger, Prometheus, Grafana and the OTel collector SHALL run only with the profile `observability`, and the Langfuse services only with the profile `langfuse`.

#### Scenario: A plain up needs no profile service

- **WHEN** the services without a profile are read from the compose files
- **THEN** each `:local` image has a builder among them, none depends on a service with a profile, and no observability or Langfuse service is among them
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_lint.py` `test_a_plain_up_is_complete_on_its_own`; `scripts/asdlc/tests/test_compose_lint.py` `test_a_plain_up_starts_no_observability_or_langfuse_service`

### Requirement: Compose services publish distinct host ports

`scripts/repo_doctor.py`, which the local gate runs, SHALL fail when two services of the compose files, their profiles and the e2e overlays publish the same host port and protocol. An overlay MAY repeat a port of the service it changes.

#### Scenario: A host port published twice fails the gate

- **WHEN** Grafana publishes the host port of the seller app, in the base files or in an overlay
- **THEN** `repo_doctor.py` exits non-zero and names the port and both services
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_a_host_port_published_twice_fails_the_doctor`

### Requirement: The local topics have one list

`platform-core/infra/topics.txt` SHALL list every Kafka topic, one per line, sorted and without duplicates. `redpanda-init` SHALL mount the file and create its topics.

#### Scenario: The topic job reads the topic list

- **WHEN** the `redpanda-init` service and `topics.txt` are read
- **THEN** the service mounts the file and creates the topics in it, and the test fails when the list is not sorted, has a duplicate or holds an invalid name
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_lint.py` `test_the_topic_job_creates_the_topics_of_the_mounted_file`

### Requirement: Compose repeats no code default of a Go service

A Go service in `docker-compose.services.yaml` SHALL NOT set a key to its code default. `UPSTREAM_*`, the observability URLs of team-gateway and values that a host variable can override are exempt, and so is team-order until its block moves.

#### Scenario: A repeated default fails the test

- **WHEN** the environment of each Go service is compared with the defaults in its code
- **THEN** no key outside the exemptions equals its default
- **VERIFIED BY**: `platform-gitops/tests/test_config_agreement.py` `test_no_compose_value_of_a_go_service_repeats_a_code_default`

### Requirement: The e2e stack runs one standing overlay

`platform-e2e/compose/standing.yaml` SHALL hold the settings the whole e2e suite needs, with `RAG_ENABLED=false`, and `agora_env.py` SHALL apply it to every compose environment. A Kubernetes preview SHALL use `platform-e2e/compose/preview.yaml` instead, which SHALL NOT set a value that names a service the preview does not deploy. An overlay of one scenario group SHALL NOT repeat a standing value.

#### Scenario: Every environment uses the standing overlay

- **WHEN** `agora_env.py` picks the overlays of a new environment
- **THEN** it picks `standing.yaml`, and the test fails when another overlay repeats a value of that file
- **VERIFIED BY**: `scripts/asdlc/tests/test_agora_env.py` `test_every_env_runs_the_standing_overlay`; `scripts/asdlc/tests/test_compose_lint.py` `test_no_scenario_overlay_repeats_the_standing_settings`

#### Scenario: A preview does not depend on the fakes

- **WHEN** `agora_env.py preview up` writes the chart values
- **THEN** team-ai keeps the mock chat backend, the short timers are set, and the test fails when an overlay value names a service that is not deployed
- **VERIFIED BY**: `scripts/asdlc/tests/test_agora_env.py` `test_a_preview_gets_no_setting_that_needs_a_service_it_does_not_deploy`
