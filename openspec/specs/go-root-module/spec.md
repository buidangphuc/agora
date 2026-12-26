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
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_the_root_module_holds_the_shared_packages_without_a_module_of_their_own`, `packages/go` `TestPackagesBelongToTheRootModule`

#### Scenario: A unit of the root module builds from source
- **WHEN** the Go files of `packages/go` and of each Go unit are read
- **THEN** they import the shared packages from the root module and never the released SDK, and the unit holds no codegen template and no `third_party` directory
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_code_of_the_root_module_uses_the_shared_packages_from_source`

#### Scenario: The root module lists only its own code
- **WHEN** `go list ./...` runs at the repository root
- **THEN** it lists packages of `packages/go`, of `contracts` and of every Go unit, and none of a test fixture or of `node_modules`
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_the_root_module_lists_only_the_shared_packages_the_units_and_the_contract`

### Requirement: One image recipe builds every Go unit without CGO

`infra/docker/go.Dockerfile` SHALL build the binaries under `cmd/` of the unit named by the build argument `UNIT`, from the repository root. The final
image SHALL run as a non-root user and hold only those binaries, and SHALL start `/server`. The build context SHALL be an allow-list that names the
module files, `packages/go` and the unit directories, and SHALL exclude dot files and `node_modules`. `analytics` SHALL keep its own Dockerfile, because
DuckDB needs CGO, under the same rules.

#### Scenario: Compose and make build a unit with the shared recipe
- **WHEN** the compose file and `make -n docker UNIT=<unit>` are read for each Go unit except `analytics`
- **THEN** exactly one service builds the unit, with the repository root as context, `infra/docker/go.Dockerfile` and `UNIT` set to its directory, and `make` uses the same recipe
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_unit_of_the_root_module_is_built_by_the_shared_dockerfile`

#### Scenario: Every service starts a binary of its image
- **WHEN** the entrypoint of each compose service that uses a Go image is read
- **THEN** the unit has a `cmd/` directory of that name, also for the services that use the default entrypoint
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_every_service_of_a_go_image_starts_a_command_of_its_unit`

#### Scenario: The images are non-root and their context is an allow-list
- **WHEN** each Go Dockerfile and its ignore file are read
- **THEN** the last stage sets `USER nonroot:nonroot`, the ignore file starts by excluding everything, every allowed path exists and covers the module files and the units, and dot files and `node_modules` stay excluded
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_go_image_runs_as_non_root_on_an_allow_list_context`

#### Scenario: A build without a unit fails
- **WHEN** the build command of the Dockerfile runs without `UNIT`
- **THEN** it exits non-zero and names `UNIT`, so no image without a binary is made
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_build_without_a_unit_fails`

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

### Requirement: The migrations of a unit live beside it and never in its service

The SQL of a unit with a database SHALL be in `contexts/<context>/migrations/<unit>`, each version with an up and a down file. The first version SHALL create the
whole schema and its fixed rows; the older chains are joined into it, and a database that ran them SHALL be created again. No unit SHALL hold a migration
or import the migration package outside its tests, so no service binary can change a schema. A changed migration SHALL select the unit of its database and carry
its risk tags.

#### Scenario: Every unit with a database has its folder
- **WHEN** `units.yaml` and the migration folders are read
- **THEN** each unit with a database has its folder with pairs of up and down files, and no folder belongs to no unit
- **VERIFIED BY**: `tools/asdlc/tests/test_migrations_leave_the_service.py` `test_every_database_unit_has_its_migration_folder`

#### Scenario: No service can migrate
- **WHEN** the files and the imports of every unit are read
- **THEN** no unit holds a migration, and no code outside tests imports `pkg/migrate`
- **VERIFIED BY**: `tools/asdlc/tests/test_migrations_leave_the_service.py` `test_no_unit_holds_or_applies_a_migration`

#### Scenario: A changed migration selects its unit
- **WHEN** a file of `contexts/<context>/migrations/<unit>` changes
- **THEN** exactly that unit is selected and its risk tags cover the folder, and a folder of an unknown unit is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_the_migrations_of_a_unit_with_a_database_belong_to_it`

### Requirement: The migration runner applies one folder

`packages/go/cmd/migrate` SHALL take one argument, a folder of SQL files, read only `DATABASE_URL`, apply what is pending and exit 0. It SHALL exit non-zero
with a message when something is missing, the database is unreachable or dirty, a file fails, or it is stopped before the end. No message SHALL show a password.

#### Scenario: The runner applies a folder once
- **WHEN** the runner runs twice on an empty database
- **THEN** both runs succeed, and the version is the newest one after each
- **VERIFIED BY**: `packages/go/cmd/migrate` `TestRunAppliesTheFolderOnce`

#### Scenario: The runner refuses a dirty database
- **WHEN** the version of the database is marked dirty
- **THEN** the run fails, names the version and changes nothing
- **VERIFIED BY**: `packages/go/cmd/migrate` `TestRunRefusesADirtyDatabase`

#### Scenario: The runner names what is missing
- **WHEN** the argument, the folder, its SQL files or `DATABASE_URL` is missing, the address is malformed or the database is unreachable
- **THEN** the run fails within 10 seconds, names the cause and shows no password
- **VERIFIED BY**: `packages/go/cmd/migrate` `TestRunNamesWhatIsMissing`

#### Scenario: A stopped run is not a success
- **WHEN** the runner is told to stop before it is done
- **THEN** it returns an error
- **VERIFIED BY**: `packages/go/cmd/migrate` `TestAStoppedRunIsNotASuccess`

### Requirement: One image recipe builds the migrations of a context

`infra/docker/migrations.Dockerfile` SHALL build `agora-<context>-migrations` from the runner and the folder named by the build argument `UNIT`
(`contexts/<context>/migrations`), without its `*.down.sql` files, which are for tests only. The image SHALL run as a non-root user, hold nothing else and take the name of the unit as its argument. A change of the
recipe or of the database bootstrap SHALL select every Go unit, and a change of the bootstrap SHALL also run the tests of `packages/go`, which prove its roles.

#### Scenario: The migration image holds the runner and the SQL of one context
- **WHEN** the recipe and its allow-list are read
- **THEN** the final image runs as non-root, starts `/migrate`, and copies only the runner and the folder in `UNIT`; without `UNIT` the build fails
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_migration_image_holds_the_runner_and_the_sql_of_one_context`

#### Scenario: The migration image holds no down file
- **WHEN** the allow-list of the recipe is read
- **THEN** it leaves every `*.down.sql` out of the build
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_migration_image_leaves_the_down_files_out`

#### Scenario: A changed recipe selects every Go unit
- **WHEN** the recipe, its allow-list or the bootstrap script changes
- **THEN** every Go unit is selected
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_the_recipe_and_the_roles_of_migrations_select_every_go_unit`

#### Scenario: A changed bootstrap runs the tests of its roles
- **WHEN** the bootstrap script of compose changes and the `go` job picks what to test
- **THEN** the tests of `packages/go` run
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_local_units.py` `test_the_shared_go_packages_are_tested_when_the_root_module_changes`

### Requirement: Each service database has three roles

The database bootstrap SHALL create `<unit>_owner` without login, `<unit>_migrator` and `<unit>_app` for each database. `<unit>_migrator` SHALL act as
`<unit>_owner` from its login on, so the address needs no extra parameter. `<unit>_app` SHALL read and write rows and use sequences, and SHALL NOT change the
schema or touch `schema_migrations`. A second run of the bootstrap SHALL keep all data and set the passwords again.

#### Scenario: Migrations run as the owner role
- **WHEN** a folder is applied with the login of the migrator
- **THEN** every table belongs to `<unit>_owner`
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestMigrationsRunAsTheOwnerRole`

#### Scenario: The service role cannot change the schema
- **WHEN** `<unit>_app` creates, alters, drops or truncates a table, or reads or writes `schema_migrations`
- **THEN** Postgres refuses each with 42501, while reading and writing rows works
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestTheServiceRoleWritesRowsOnly`

#### Scenario: The bootstrap runs again on a live server
- **WHEN** the bootstrap runs a second time after a password was changed
- **THEN** it succeeds, no row and no version is lost, and the configured password works again
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestTheBootstrapRunsAgainOnALiveServer`

#### Scenario: The migrations of every unit are checked
- **WHEN** the folder of a unit is applied to an empty database, applied again, and applied to a database marked dirty
- **THEN** the first two runs succeed, the last one is refused, and `<unit>_app` has rights on every row and none on the schema or the version table
- **VERIFIED BY**: `contexts/audit/audit/internal/store` `TestMigrationFolder`, `contexts/ai/eval/internal/store` `TestMigrationFolder`, `contexts/catalog/listing/internal/store` `TestMigrationFolder`, `contexts/catalog/search/internal/store` `TestMigrationFolder`, `contexts/community/engagement/internal/store` `TestMigrationFolder`, `contexts/growth/promotion/internal/store` `TestMigrationFolder`, `contexts/growth/referral/internal/store` `TestMigrationFolder`, `contexts/identity/identity/internal/store` `TestMigrationFolder`, `contexts/identity/verification/internal/store` `TestMigrationFolder`, `contexts/messaging/chat/internal/store` `TestMigrationFolder`, `contexts/messaging/notification/internal/store` `TestMigrationFolder`, `contexts/ordering/order/internal/store` `TestMigrationFolder`, `contexts/payment/payment/internal/store` `TestMigrationFolder`

#### Scenario: A migration that breaks the roles is refused
- **WHEN** a migration takes a right on rows from `<unit>_app`, or lets it change a schema or the database, empty a table, or read or write the version table
- **THEN** the check fails and names the table or the statement
- **VERIFIED BY**: `packages/go/pkg/testkit` `TestCheckMigrationsNamesTheBrokenRule`

### Requirement: The SQL of a new migration is checked

The gate SHALL refuse a migration that grants or revokes rights, handles roles or extensions, uses `SECURITY DEFINER` or `COPY ... PROGRAM`, updates or deletes
without `WHERE`, or holds a statement that cannot run in one transaction. It SHALL refuse a migration that was edited, renamed or deleted after it was merged,
and a new one with a lower number than an existing one.

#### Scenario: A refused statement is named
- **WHEN** a migration holds one of these statements
- **THEN** the check fails and names the file and the rule
- **VERIFIED BY**: `tools/asdlc/tests/test_sql_check.py` `test_a_refused_statement_is_named`

#### Scenario: A merged migration stays as it is
- **WHEN** a merged migration is edited, renamed or deleted, or a new one has a lower number
- **THEN** the check fails and names the file
- **VERIFIED BY**: `tools/asdlc/tests/test_sql_check.py` `test_an_edited_or_out_of_order_file_is_refused`
