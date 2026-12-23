## Why

The local compose files repeat what the code already says: 87 environment entries of the Go services equal the code default, and
every migrate job and Go service repeats the same block. The topic list is one long line inside a shell command. The settings that
the e2e suite needs all the time are spread over eight overlay files, and `agora_env.py` applied only two of them. A plain
`docker compose up` also starts five observability services that most local work does not use, and nothing stops two services from
publishing the same host port.

## What Changes

- YAML anchors carry the shared Go environment and the migrate job. Entries equal to the code default are gone, except
  `UPSTREAM_*`, the observability URLs of the gateway and entries that a host variable can override.
- Kafka UI, Jaeger, Prometheus, Grafana and the OTel collector run only with the profile `observability`.
- `platform-core/infra/topics.txt` is the topic list. `redpanda-init` mounts it.
- `platform-e2e/compose/standing.yaml` holds the always-on e2e settings and is the default of `agora_env.py`. The eight overlays it
  replaces are deleted. RAG is off in the e2e stack and stays on in plain compose.
- `platform-e2e/compose/preview.yaml` holds the settings of the Kubernetes preview: the short timers of `standing.yaml` and RAG off,
  without the fakes, which the preview does not deploy.
- `repo_doctor.py` fails on a host port that two compose services publish.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `deploy-runtime`: a plain `up` is complete, host ports are unique, one topic list, no repeated defaults, one standing e2e overlay.
- `ml-stores-erasure`: the dead-letter topics come from the topic list; the consumer settings may come from the code defaults.

## Impact

- `docker-compose.services.yaml`, `platform-core/infra`, `platform-e2e/compose`, `scripts/repo_doctor.py`, `scripts/devenv/agora_env.py`.
- An e2e environment with team-ai needs the `llm-fake` image.

## Non-goals

Moving or renaming compose files and services, the `build:` sections, and the defaults that team-order still repeats: its block
changes with its move.

## Non-functional requirements

- Resources: a plain `up` starts five containers fewer.
- Correctness: every Go service loads the same settings as before the change.
- Operability: the gateway keeps its observability URLs, so the profile can be added to a running stack.

## Data classification

No data is collected or stored. The local credentials in the compose files are unchanged development values.

## Threat model

- Exposure: the fakes publish their ports on 127.0.0.1 only, and only in the e2e stack.
- Silent change of behaviour: a deleted entry follows a later change of the code default. That is intended; a test keeps such entries
  from coming back.
- Mixed-up services: a duplicate host port could send a browser or a test to the wrong service. The lint stops it.
