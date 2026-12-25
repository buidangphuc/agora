## MODIFIED Requirements

### Requirement: A Go unit has one place and one name

A Go unit SHALL be at `contexts/<context>/<id>`, and the gateway at `edge/gateway`. The id of the unit in `units.yaml` SHALL be its compose service, DNS
name, chart name and error domain. Its image SHALL be `agora-<id>`, its database `<id>_db`, its address variable `UPSTREAM_<ID>_ADDR`, its consumer groups
`<id>.<purpose>`, its erasure dead-letter topic `identity.events.<id>.dlq` and its service principal `service-<id>`. Compose SHALL set no `container_name`
for it. The old name SHALL appear only in plans, metrics, archived changes, ADRs, changelogs and references to an old commit.

#### Scenario: Every Go unit has its final place and name
- **WHEN** `units.yaml` is read
- **THEN** it holds 15 Go units and none has a planned path or id
- **VERIFIED BY**: `tools/asdlc/tests/test_unit_names.py` `test_every_go_unit_has_its_final_place_and_name`

#### Scenario: The map, compose and the cluster use the id
- **WHEN** `units.yaml`, the compose file, the chart values and the database list are read for each Go unit
- **THEN** each names the unit by its id, the image is `agora-<id>`, no service of the unit has a `container_name`, and the chart sets its `GRPC_PORT`
- **VERIFIED BY**: `tools/asdlc/tests/test_unit_names.py` `test_the_map_compose_and_the_cluster_use_the_id`, `test_the_chart_and_the_database_list_use_the_id`

#### Scenario: Callers reach a unit by its id
- **WHEN** the database of each Go unit and every `UPSTREAM_<ID>_ADDR` in compose are read
- **THEN** the database is `<id>_db` and every address is `<id>:<port>` with the port of `units.yaml`
- **VERIFIED BY**: `tools/asdlc/tests/test_unit_names.py` `test_the_database_derives_from_the_id`, `test_every_address_derives_from_the_id`

#### Scenario: Principals, groups and the erasure topic derive from the id
- **WHEN** the production code of each Go unit is read
- **THEN** its service principal is `service-<id>`, its consumer group defaults start with `<id>.` and its erasure dead-letter topic is `identity.events.<id>.dlq`
- **VERIFIED BY**: `tools/asdlc/tests/test_unit_names.py` `test_principals_consumer_groups_and_the_erasure_topic_derive_from_the_id`

#### Scenario: A name that differs from the map is rejected
- **WHEN** the runtime name, image, port or database of a Go unit in `units.yaml` does not match compose
- **THEN** `repo_doctor` exits non-zero and names the unit and the value that differs
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_map_that_disagrees_with_the_deployment_fails_the_doctor`

#### Scenario: The old name is gone
- **WHEN** the tracked files outside plans, metrics, archived changes, ADRs, changelogs and references to an old commit are searched for the old name of each Go unit
- **THEN** no file content and no file name has it
- **VERIFIED BY**: `tools/asdlc/tests/test_unit_names.py` `test_the_old_name_is_left_only_in_history`
