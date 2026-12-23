# go-root-module Specification

## Purpose
One Go module for the shared packages, the Go units and the contract tests, with one image recipe and one place and name per unit.

## Requirements

### Requirement: One root module holds the shared packages, the Go units and the contract

The root `go.mod` SHALL be the module `github.com/buidangphuc/agora` and the only Go module of the repository outside test fixtures: it holds
`packages/go`, every Go unit of `units.yaml` and `contracts`. It SHALL hold no `replace` directive and no requirement on a released copy of the
shared packages, SHALL pin golangci-lint as a `tool` directive, and the repository SHALL hold no `go.work`. Code SHALL import the shared packages as
`github.com/buidangphuc/agora/packages/go/pkg/<package>`. A Go unit SHALL hold no codegen template and no `third_party` directory.

#### Scenario: There is one module
- **WHEN** the root `go.mod` and the tracked module files are read
- **THEN** the module line is `github.com/buidangphuc/agora`, the golangci-lint `tool` line is there, and there is no `replace` line, no released SDK, no other `go.mod` or `go.sum` and no `go.work`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_the_root_module_holds_the_shared_packages_without_a_module_of_their_own`, `packages/go` `TestPackagesBelongToTheRootModule`

#### Scenario: A unit of the root module builds from source
- **WHEN** the Go files of `packages/go` and of each Go unit are read
- **THEN** they import the shared packages from the root module and never the released SDK, and the unit holds no codegen template and no `third_party` directory
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_code_of_the_root_module_uses_the_shared_packages_from_source`

#### Scenario: The root module lists only its own code
- **WHEN** `go list ./...` runs at the repository root
- **THEN** it lists packages of `packages/go`, of `contracts` and of every Go unit, and none of a test fixture or of `node_modules`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_the_root_module_lists_only_the_shared_packages_the_units_and_the_contract`

### Requirement: One image recipe builds every Go unit without CGO

`infra/docker/go.Dockerfile` SHALL build the binaries under `cmd/` of the unit named by the build argument `UNIT`, from the repository root. The final
image SHALL run as a non-root user and hold only those binaries, and SHALL start `/server`. The build context SHALL be an allow-list that names the
module files, `packages/go` and the unit directories, and SHALL exclude dot files and `node_modules`. `analytics` SHALL keep its own Dockerfile, because
DuckDB needs CGO, under the same rules.

#### Scenario: Compose and make build a unit with the shared recipe
- **WHEN** the compose file and `make -n docker UNIT=<unit>` are read for each Go unit except `analytics`
- **THEN** exactly one service builds the unit, with the repository root as context, `infra/docker/go.Dockerfile` and `UNIT` set to its directory, and `make` uses the same recipe
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_unit_of_the_root_module_is_built_by_the_shared_dockerfile`

#### Scenario: Every service starts a binary of its image
- **WHEN** the entrypoint of each compose service that uses a Go image is read
- **THEN** the unit has a `cmd/` directory of that name, also for the services that use the default entrypoint
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_every_service_of_a_go_image_starts_a_command_of_its_unit`

#### Scenario: The images are non-root and their context is an allow-list
- **WHEN** each Go Dockerfile and its ignore file are read
- **THEN** the last stage sets `USER nonroot:nonroot`, the ignore file starts by excluding everything, every allowed path exists and covers the module files and the units, and dot files and `node_modules` stay excluded
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_go_image_runs_as_non_root_on_an_allow_list_context`

#### Scenario: A build without a unit fails
- **WHEN** the build command of the Dockerfile runs without `UNIT`
- **THEN** it exits non-zero and names `UNIT`, so no image without a binary is made
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_build_without_a_unit_fails`

### Requirement: A migrate job needs no server settings

Every `<id>-migrate` job SHALL run the image of its service with the arguments `migrate up` and SHALL pass only `ENV`, `DATABASE_URL` and, for `eval`,
`EVAL_RO_PASSWORD`. The image sets no `GRPC_PORT`, so `migrate up` SHALL NOT need one.

#### Scenario: Every migrate job runs the subcommand of its service image
- **WHEN** the compose services named `<id>-migrate` are read
- **THEN** each has the image of `<id>` and the command `migrate up`
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_go_services.py` `test_a_migrate_service_runs_the_service_image_with_the_migrate_subcommand`

#### Scenario: The eval migrate job sets only its environment and database
- **WHEN** the built `eval` binary runs `migrate up` with `ENV=local` and `DATABASE_URL` of an unreachable database, and again without `DATABASE_URL`
- **THEN** the first run fails on the connection and not on a missing setting, and the second exits non-zero and names `DATABASE_URL`
- **VERIFIED BY**: `eval` `internal/app` `TestMigrateUpNeedsOnlyEnvAndDatabaseURL`

### Requirement: A Go unit has one place and one name

A Go unit SHALL be at `contexts/<context>/<id>`, and the gateway at `edge/gateway`. The id of the unit in `units.yaml` SHALL be its compose service, DNS
name, chart name and error domain. Its image SHALL be `agora-<id>`, its database `<id>_db`, its address variable `UPSTREAM_<ID>_ADDR`, its consumer groups
`<id>.<purpose>`, its erasure dead-letter topic `identity.events.<id>.dlq` and its service principal `service-<id>`. Compose SHALL set no `container_name`
for it. The old name SHALL appear only in plans, metrics, archived changes, ADRs, changelogs and references to an old commit.

#### Scenario: Every Go unit has its final place and name
- **WHEN** `units.yaml` is read
- **THEN** it holds 15 Go units and none has a planned path or id
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_every_go_unit_has_its_final_place_and_name`

#### Scenario: The map, compose and the cluster use the id
- **WHEN** `units.yaml`, the compose file, the chart values, the image list and the database and Vault lists are read for each Go unit
- **THEN** each names the unit by its id, the image is `agora-<id>`, no service of the unit has a `container_name`, and the chart sets its `GRPC_PORT`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_map_compose_and_the_cluster_use_the_id`, `test_the_chart_the_image_list_and_the_secret_lists_use_the_id`

#### Scenario: Callers reach a unit by its id
- **WHEN** the database of each Go unit and every `UPSTREAM_<ID>_ADDR` in compose are read
- **THEN** the database is `<id>_db` and every address is `<id>:<port>` with the port of `units.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_database_derives_from_the_id`, `test_every_address_derives_from_the_id`

#### Scenario: Principals, groups and the erasure topic derive from the id
- **WHEN** the production code of each Go unit is read
- **THEN** its service principal is `service-<id>`, its consumer group defaults start with `<id>.` and its erasure dead-letter topic is `identity.events.<id>.dlq`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_principals_consumer_groups_and_the_erasure_topic_derive_from_the_id`

#### Scenario: A name that differs from the map is rejected
- **WHEN** the runtime name, image, port or database of a Go unit in `units.yaml` does not match compose
- **THEN** `repo_doctor` exits non-zero and names the unit and the value that differs
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_map_that_disagrees_with_the_deployment_fails_the_doctor`

#### Scenario: The old name is gone
- **WHEN** the tracked files outside plans, metrics, archived changes, ADRs, changelogs and references to an old commit are searched for the old name of each Go unit
- **THEN** no file content and no file name has it
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_old_name_is_left_only_in_history`
