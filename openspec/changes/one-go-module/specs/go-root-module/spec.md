## ADDED Requirements

### Requirement: One root module holds the shared packages and the moved units

The root `go.mod` SHALL be the module `github.com/buidangphuc/agora` and the only module of `packages/go` and of every Go unit without a `go.mod` of its own. It SHALL hold no `replace` directive and no requirement on a released copy of the shared packages, and the repository SHALL hold no `go.work`. Code of the root module SHALL import the shared packages as `github.com/buidangphuc/agora/packages/go/pkg/<package>`. A Go unit that has not moved SHALL keep its own `go.mod` and require the released SDK at `v1.2.0`.

#### Scenario: The shared packages have no module of their own
- **WHEN** the root `go.mod` and the files of `packages/go` are read
- **THEN** the module line is `github.com/buidangphuc/agora`, and there is no `replace` line, no released SDK, no `go.mod` or `go.sum` under `packages/go` and no `go.work`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_the_root_module_holds_the_shared_packages_without_a_module_of_their_own`, `packages/go` `TestPackagesBelongToTheRootModule`

#### Scenario: A unit of the root module builds from source
- **WHEN** the Go files of `packages/go` and of each unit without a `go.mod` are read
- **THEN** they import the shared packages from the root module and never the released SDK, and the unit holds no codegen template or Dockerfile
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_code_of_the_root_module_uses_the_shared_packages_from_source`

#### Scenario: A unit that has not moved keeps the released SDK
- **WHEN** the `go.mod` and the Go files of each unit with its own module are read
- **THEN** the released SDK is required at `v1.2.0` and no file imports `packages/go`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_unit_outside_the_root_module_requires_the_released_sdk`

#### Scenario: The root module leaves other modules out
- **WHEN** `go list ./...` runs at the repository root
- **THEN** it lists packages of `packages/go` and of the moved units, and none of a unit with its own module, of a test fixture or of `node_modules`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_the_root_module_lists_no_package_of_a_unit_with_its_own_module`

### Requirement: One image recipe builds every unit of the root module

`infra/docker/go.Dockerfile` SHALL build the binaries under `cmd/` of the unit named by the build argument `UNIT`, from the repository root. The final image SHALL run as a non-root user and hold only those binaries. The build context SHALL be an allow-list that names the module files, `packages/go` and the unit directories, and SHALL exclude dot files and `node_modules`.

#### Scenario: Compose and make build a unit with the shared recipe
- **WHEN** the compose file and `make -n docker UNIT=<unit>` are read for each unit of the root module
- **THEN** exactly one service builds the unit, with the repository root as context, `infra/docker/go.Dockerfile` and `UNIT` set to its directory, and `make` uses the same recipe
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_unit_of_the_root_module_is_built_by_the_shared_dockerfile`

#### Scenario: The image is non-root and its context is an allow-list
- **WHEN** the Dockerfile and its ignore file are read
- **THEN** the last stage sets `USER nonroot:nonroot`, the ignore file starts by excluding everything, every allowed path exists and covers the module files and the units, and dot files and `node_modules` stay excluded
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_the_shared_dockerfile_runs_as_non_root_on_an_allow_list_context`

#### Scenario: A build without a unit fails
- **WHEN** the build command of the Dockerfile runs without `UNIT`
- **THEN** it exits non-zero and names `UNIT`, so no image without a binary is made
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_build_without_a_unit_fails`

### Requirement: A moved unit has one name

The id of a moved Go unit in `units.yaml` SHALL be its compose service, DNS name, chart name and error domain. Its image SHALL be `agora-<id>`, its database `<id>_db`, its address variable `UPSTREAM_<ID>_ADDR`, its consumer groups `<id>.<purpose>`, its erasure dead-letter topic `identity.events.<id>.dlq` and its service principal `service-<id>`. Compose SHALL set no `container_name` for it. The old name SHALL appear only in plans, metrics, archived changes, ADRs and changelogs.

#### Scenario: The map, compose and the cluster use the id
- **WHEN** `units.yaml`, the compose file, the chart values, the image list and the database and Vault lists are read for each moved unit
- **THEN** each names the unit by its id, the image is `agora-<id>`, no service of the unit has a `container_name`, and the chart sets its `GRPC_PORT`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_map_compose_and_the_cluster_use_the_id`

#### Scenario: Callers reach a moved unit by its id
- **WHEN** the database of each moved unit and every `UPSTREAM_<ID>_ADDR` in compose are read
- **THEN** the database is `<id>_db` and every address is `<id>:<port>` with the port of `units.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_database_and_the_addresses_derive_from_the_id`

#### Scenario: Principals, groups and the erasure topic derive from the id
- **WHEN** the production code of each moved unit is read
- **THEN** its service principal is `service-<id>`, its consumer group defaults start with `<id>.` and its erasure dead-letter topic is `identity.events.<id>.dlq`
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_principals_consumer_groups_and_the_erasure_topic_derive_from_the_id`

#### Scenario: A name that differs from the map is rejected
- **WHEN** the runtime name, image, port or database of a moved unit in `units.yaml` does not match compose
- **THEN** `repo_doctor` exits non-zero and names the unit and the value that differs
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_map_that_disagrees_with_the_deployment_fails_the_doctor`

#### Scenario: The old name is gone
- **WHEN** the tracked files outside plans, metrics, archived changes, ADRs and changelogs are searched for the old name of each moved unit
- **THEN** no file content and no file name has it
- **VERIFIED BY**: `scripts/asdlc/tests/test_unit_names.py` `test_the_old_name_is_left_only_in_history`
