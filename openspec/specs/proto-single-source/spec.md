# proto-single-source Specification

## Purpose
TBD - created by archiving change one-proto-source. Update Purpose after archive.

## Requirements

### Requirement: The contract has one source

`platform-core/packages/proto` SHALL be the only place in the units (`team-*`, `platform-*`, `fe-*`) that holds `.proto` files.
Every `buf.gen*.yaml` of a consumer SHALL name that directory as its only input and list the packages the unit needs.
`scripts/repo_doctor.py` SHALL exit non-zero when a unit holds another `.proto` file or when an input points elsewhere.

#### Scenario: A second proto file is rejected
- **WHEN** `repo_doctor` runs on a workspace where `contexts/ordering/order/proto/platform/order/v1/order.proto` exists
- **THEN** it exits non-zero and names that file and `platform-core/packages/proto`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_proto_file_outside_the_source_fails_the_doctor`

#### Scenario: A codegen input outside the source is rejected
- **WHEN** the `buf.gen.yaml` or `buf.gen.local.yaml` of a unit reads its input from `proto`, or names no input
- **THEN** `repo_doctor` exits non-zero and names the file and `platform-core/packages/proto`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_codegen_input_that_is_not_the_source_fails_the_doctor`

#### Scenario: The real workspace has one proto source
- **WHEN** `repo_doctor` runs on the workspace
- **THEN** it exits zero and reports no second copy and no other input
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_real_workspace_has_one_proto_source`

### Requirement: Every consumer generates its own code from the source

Each consumer SHALL generate into its own gitignored directory with its own import prefix. The three frontend apps SHALL share
one consumer, `fe-platform/packages/contract`. `team-ai` SHALL generate the
packages it lists in `scripts/gen_proto.py` from the same source, and its image SHALL receive the source as the named build
context `contract`. A change of the contract SHALL make the feature environment rebuild every image that contains generated code.

#### Scenario: Consumer code is generated from the source and builds
- **WHEN** codegen and then `go build ./...` run in every Go service
- **THEN** every service builds with the current contract
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `consumers-build`

#### Scenario: team-ai generates from the source
- **WHEN** `scripts/gen_proto.py` collects its input
- **THEN** every file comes from `platform-core/packages/proto`, and each package that a collected file imports is collected too
- **VERIFIED BY**: `team-ai/tests/unit/test_gen_proto.py` `test_protos_come_from_the_platform_core_contract`, `test_collected_protos_include_every_package_they_import`

#### Scenario: A contract change rebuilds its consumers
- **WHEN** a file under `platform-core/packages/proto` changes
- **THEN** the feature environment rebuilds each service that has a `buf.gen.yaml`, each frontend app and each service whose image takes the contract as a build context, and no other service
- **VERIFIED BY**: `scripts/asdlc/tests/test_agora_env.py` `test_changed_builders_rebuilds_proto_consumers_on_contract_change`, `test_changed_builders_rebuilds_every_frontend_on_a_contract_change`

#### Scenario: team-ai codegen without the contract fails
- **WHEN** `scripts/gen_proto.py` runs where the contract directory holds no `.proto` file
- **THEN** it exits non-zero and names the directory, so an image build without the `contract` context does not succeed
- **VERIFIED BY**: `team-ai/tests/unit/test_gen_proto.py` `test_codegen_without_the_contract_fails`
