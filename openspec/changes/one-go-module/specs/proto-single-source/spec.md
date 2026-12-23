## MODIFIED Requirements

### Requirement: Every consumer generates its own code from the source

The Go units of the root module SHALL be one consumer: `packages/go/buf.gen.yaml` SHALL generate the whole contract into the gitignored
`packages/go/gen`. Every other consumer SHALL generate into its own gitignored directory with its own import prefix. The three frontend apps SHALL share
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
- **THEN** the feature environment rebuilds each unit of the root module, each service that has a `buf.gen.yaml`, each frontend app and each service whose image takes the contract as a build context, and no other service
- **VERIFIED BY**: `scripts/asdlc/tests/test_agora_env.py` `test_changed_builders_rebuilds_proto_consumers_on_contract_change`, `test_changed_builders_rebuilds_every_go_image_on_a_shared_go_input`, `test_changed_builders_rebuilds_every_frontend_on_a_contract_change`

#### Scenario: team-ai codegen without the contract fails
- **WHEN** `scripts/gen_proto.py` runs where the contract directory holds no `.proto` file
- **THEN** it exits non-zero and names the directory, so an image build without the `contract` context does not succeed
- **VERIFIED BY**: `team-ai/tests/unit/test_gen_proto.py` `test_codegen_without_the_contract_fails`

#### Scenario: The units of the root module share one generated package
- **WHEN** `packages/go/buf.gen.yaml` and the tracked files of `packages/go/gen` are read
- **THEN** the only input is `platform-core/packages/proto`, the import prefix is `github.com/buidangphuc/agora/packages/go/gen`, and no generated file is tracked
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_one_template_generates_the_shared_stubs_from_the_contract_source`
