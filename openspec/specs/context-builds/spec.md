# context-builds Specification

## Purpose
How a merge becomes images: what the CI tests and builds for a context, the green build it keeps, and the image names of each environment.

## Requirements

### Requirement: The CI builds what a merge changed and deploys nothing

`pipeline.py ci` SHALL look at every context with settings in an environment, one after another. It SHALL compare the code with the commit of the last green build of the context, test the changed services with the gate
(`UNITS=... ci_local.sh go web`, only the jobs that are needed), build their images from the committed code and push them. It SHALL then write `<context>.yaml` in `ci/builds` with the commit and, for each service and environment, the tag of its image
and of its migration image. A service without a change SHALL keep its images. Documents SHALL NOT count as a change. It SHALL write nothing to `ci/gitops` and SHALL need no cluster. Uncommitted changes, a failing test and a kind
that cannot be built SHALL stop the context before a build is kept. A red context SHALL keep its last green build, SHALL NOT stop another one, and SHALL make the run fail. `pipeline.py ci <context>` SHALL test and build all
services of that context again.

#### Scenario: The CI builds what a merge changed and deploys nothing

- **WHEN** a merge changes one service, the documents of a second and the settings of a third
- **THEN** only the first is tested and built, a second run finds nothing new, a named context is built again, and no environment changes
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_ci_builds_what_a_merge_changed_and_deploys_nothing`

#### Scenario: The CI keeps a build and releases nothing

- **WHEN** the CI of a context is green
- **THEN** its file holds the commit and the images of every service, unchanged services keep theirs, and `ci/gitops` gets no commit
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_ci_keeps_a_build_and_releases_nothing`

#### Scenario: A red context keeps its last build and stops no other

- **WHEN** the tests of one of two changed contexts fail
- **THEN** the other one gets a new build, the run fails and names the first, whose last build stays, and the next run tests it again
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_red_context_keeps_its_last_build_and_stops_no_other`

#### Scenario: Only changed services are tested and built

- **WHEN** one of two services of a context changed, the other got a new README, and another context changed too
- **THEN** only the changed service is tested and built, and the other keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_only_changed_services_are_tested_and_built`

#### Scenario: Uncommitted code is refused

- **WHEN** the checkout has uncommitted changes
- **THEN** the CI and a release fail, and nothing is built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_uncommitted_code_is_refused`

#### Scenario: A failing test stops the release

- **WHEN** a test of a changed service fails
- **THEN** nothing is built, no build is kept, and no release file is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failing_test_stops_the_release`

#### Scenario: The gate tests the named services

- **WHEN** services are tested
- **THEN** the gate runs the job of their kind for exactly these services, and its failure is the failure of the run
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_gate_tests_the_named_services`

#### Scenario: A Python service is refused

- **WHEN** a context holds a changed Python service
- **THEN** the run fails and names the kind
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_python_service_is_refused`

### Requirement: Every environment has images of its own name

An image SHALL be pushed as `<env>/agora-<service>` for each environment in which the service has settings, and the chart of an environment SHALL read only the images under its name. A Go service and a migration image SHALL be
built once and get the same tag under each name, so that equal tags prove that an environment runs what was tried before it. A web app SHALL be built once for each environment with the addresses in `build` of
`envs/<env>/services/<app>.yaml`, and built again when one of these files changed. An address that its Dockerfile takes and that has no value SHALL stop the run before the tests.

#### Scenario: Every environment has an image name of its own

- **WHEN** the settings of the environments are read
- **THEN** the registry path of each one ends with its name
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_every_environment_has_an_image_name_of_its_own`

#### Scenario: The images of a run wait for the build lock once

- **WHEN** two Go services are built for two environments
- **THEN** each image is built once under one lock and pushed with the same tag under both names
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_images_of_a_run_wait_for_the_build_lock_once`

#### Scenario: A web app is built with the addresses of its environment

- **WHEN** Go services and a web app are built together for two environments
- **THEN** the web app uses its own Dockerfile and is built once for each environment with every `NEXT_PUBLIC_*` value of its settings; the Go services are built once
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_is_built_with_the_addresses_of_its_environment`

#### Scenario: A web app without an address is refused

- **WHEN** the Dockerfile takes an address that the settings of one environment do not hold
- **THEN** the run names it, and nothing is tested, built or kept
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_without_an_address_is_refused`

#### Scenario: A changed address builds only the web app again

- **WHEN** the settings of a web app and of a Go service change
- **THEN** the web app is built again and the Go service keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_changed_address_builds_only_the_web_app_again`
