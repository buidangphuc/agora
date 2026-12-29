## REMOVED Requirements

### Requirement: A changed service is tested and built

**Reason**: the build step runs no tests. The checks of each part run before it, in clean containers.

**Migration**: "A changed service is built" and "A merge is tested only when its tree was not green".

### Requirement: The CI builds every kind of service

**Reason**: its scenario "The gate tests a Python service" has no test, because the build runs none.

**Migration**: "The CI builds services of every kind", with every other scenario unchanged.

## ADDED Requirements

### Requirement: A changed service is built

`pipeline.py ci` SHALL look at every context with settings in an environment, one after another. It SHALL compare the code with the commit of the last green build of the context, build the images of the changed services from the committed code and push them, and SHALL run no test. It SHALL then write `<context>.yaml` in `ci/builds` with the commit and, for each service and environment, the tag of its image and of its migration image. A service without a change SHALL keep its images. Documents SHALL NOT count as a change. It SHALL write nothing to `ci/gitops` and SHALL need no cluster. Uncommitted changes, a failing build and a kind that cannot be built SHALL stop the context before a build is kept. A red context SHALL keep its last green build, SHALL NOT stop another one, and SHALL make the run fail. `pipeline.py ci <context>` SHALL build all services of that context again.

#### Scenario: The CI builds what a merge changed and deploys nothing

- **WHEN** a merge changes one service, the documents of a second and the settings of a third
- **THEN** only the first is built, a second run finds nothing new, a named context is built again, and no environment changes
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_ci_builds_what_a_merge_changed_and_deploys_nothing`

#### Scenario: The CI keeps a build and releases nothing

- **WHEN** the CI of a context is green
- **THEN** its file holds the commit and the images of every service, unchanged services keep theirs, and `ci/gitops` gets no commit
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_ci_keeps_a_build_and_releases_nothing`

#### Scenario: A red context keeps its last build and stops no other

- **WHEN** the build of one of two changed contexts fails
- **THEN** the other one gets a new build, the run fails and names the first, whose last build stays, and the next run builds it again
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_red_context_keeps_its_last_build_and_stops_no_other`

#### Scenario: Only changed services are built

- **WHEN** one of two services of a context changed, the other got a new README, and another context changed too
- **THEN** only the changed service is built, and the other keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_only_changed_services_are_built`

#### Scenario: Uncommitted code is refused

- **WHEN** the checkout has uncommitted changes
- **THEN** the CI and a release fail, and nothing is built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_uncommitted_code_is_refused`

#### Scenario: A failing build stops the release

- **WHEN** the build of a changed service fails
- **THEN** no build is kept and no release file is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failing_build_stops_the_release`

### Requirement: The CI builds services of every kind

The CI SHALL build Go services, Python services and web apps. A Python service SHALL be built with the Dockerfile, contexts and arguments of compose, and a Go service with a Dockerfile of its own SHALL use it. One image per code SHALL serve every environment, except for web apps, whose addresses are part of the build. No image SHALL run as root.

#### Scenario: A Python service is built as compose builds it

- **WHEN** the CI builds ai for dev and staging
- **THEN** one image is built with the Dockerfile, context, named context and build args of compose, and it gets the same tag in both environments
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_a_python_service_is_built_as_compose_builds_it`

#### Scenario: A Go service with a Dockerfile of its own uses it

- **WHEN** the CI builds analytics and audit
- **THEN** analytics uses its own Dockerfile and gets no migrations image, audit uses the shared Go recipe and gets one
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_a_go_service_with_a_dockerfile_of_its_own_uses_it`

#### Scenario: An input of an image builds it again

- **WHEN** the lock file, the Dockerfile, a contract, the Go SDK or go.sum changes
- **THEN** exactly those of ai and analytics that use the file count as changed
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_an_input_of_an_image_builds_it_again`

#### Scenario: A web app needs its addresses and nothing else

- **WHEN** buyer or seller has all addresses, but no optional value
- **THEN** the build is accepted with exactly these values
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_a_web_app_needs_its_addresses_and_nothing_else`

#### Scenario: A missing address is named

- **WHEN** one required address of buyer or seller is missing
- **THEN** the CI stops and names the app and the address
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_a_missing_address_is_named`

#### Scenario: An optional value is used when it is given

- **WHEN** the settings of buyer name a GTM id or a legal version
- **THEN** the value is passed to the build
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_an_optional_value_is_used_when_it_is_given`

#### Scenario: An image does not run as root

- **WHEN** the final stage of the Dockerfile of ai, analytics, buyer or seller is read
- **THEN** its last USER is not root
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_an_image_does_not_run_as_root`

#### Scenario: The image of analytics depends only on its code

- **WHEN** the Dockerfile of analytics builds the programs
- **THEN** they get a fixed file time
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_the_image_of_analytics_depends_only_on_its_code`

#### Scenario: What a test run leaves behind is not in the image of ai

- **WHEN** the tests of ai ran in the checkout before the build
- **THEN** Python caches and generated stubs are ignored by the build
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images.py` `test_what_a_test_run_leaves_behind_is_not_in_the_image_of_ai`

### Requirement: A merge is tested only when its tree was not green

The workflow `ci` SHALL run on every branch. On `main` it SHALL run the checks of the parts that changed since the newest older commit of `main` whose checks were not red. It SHALL test nothing again when that commit is the first parent, the tree of the merge is the tree of the branch, and the checks of the branch commit were green. Only the jobs `plan`, `go`, `python` and `web` decide this, not the build or the release; a status that cannot be read SHALL count as red. The build and the automatic release SHALL run on `main` only, and a red check SHALL stop the build.

#### Scenario: A merge of a green tree is not tested again

- **WHEN** a merge has the tree of its branch
- **THEN** it counts as tested exactly when the branch commit has a green status
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_merge_of_a_green_tree_is_not_tested_again`

#### Scenario: A merge with another tree is tested

- **WHEN** `main` moved before the merge, so that its tree differs from the branch
- **THEN** it does not count as tested
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_merge_with_another_tree_is_tested`

#### Scenario: A merge after a red one tests both

- **WHEN** the merge before was red
- **THEN** the parts that both merges changed are tested
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_merge_after_a_red_one_tests_both`

#### Scenario: Only the checks decide whether a commit is green

- **WHEN** the release or the build of a commit is red and its checks are green
- **THEN** the commit counts as green
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_only_the_checks_decide_whether_a_commit_is_green`

#### Scenario: An unknown status is not green

- **WHEN** Gitea does not answer for the status of a commit
- **THEN** the commit does not count as green
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_an_unknown_status_is_not_green`

#### Scenario: The build waits for green checks on main

- **WHEN** the workflow `ci` is read
- **THEN** it starts on every branch, the build and the automatic release run on `main` only, and the build does not run after a failed check
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_merge_starts_the_ci`

## MODIFIED Requirements

### Requirement: Every environment has images of its own name

An image SHALL be pushed as `<env>/agora-<service>` for each environment in which the service has settings, and the chart of an environment SHALL read only the images under its name. A Go service and a migration image SHALL be
built once and get the same tag under each name, so that equal tags prove that an environment runs what was tried before it. A web app SHALL be built once for each environment with the addresses in `build` of
`envs/<env>/services/<app>.yaml`, and built again when one of these files changed. An address that its Dockerfile takes and that has no value SHALL stop the run before anything is built.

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
- **THEN** the run names it, and nothing is built or kept
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_without_an_address_is_refused`

#### Scenario: A changed address builds only the web app again

- **WHEN** the settings of a web app and of a Go service change
- **THEN** the web app is built again and the Go service keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_changed_address_builds_only_the_web_app_again`
