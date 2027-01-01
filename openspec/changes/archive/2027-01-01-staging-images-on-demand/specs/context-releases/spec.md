## MODIFIED Requirements

### Requirement: A release takes a green build

`deploy.py` SHALL test and build nothing. A release of contexts to `dev` SHALL take the images that the newest green build in `ci/builds` of a commit in the history of the checkout holds for `dev`. When code of a service of the call changed after that build, or the build
misses an environment of the service, the call SHALL be refused before anything is written. Documents SHALL NOT count as a change. Uncommitted changes SHALL be refused, because a release publishes the settings of its commit. While `staging` is switched off, a build SHALL make no image of a web app for it; the other images carry the same tag under both names and SHALL be made for both. WHEN `staging` is on again, the next run of the workflow `ci` SHALL build the web apps that lack an image for it, and until then a promotion of them SHALL be refused with that step.

#### Scenario: A release without a green build is refused

- **WHEN** a service of the call has code that no green build holds
- **THEN** the call fails, names the context, the service and the workflow `ci`, tests nothing and writes nothing; a change of documents alone needs no new build
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_without_a_green_build_is_refused`

#### Scenario: After a failed release the same build is released again

- **WHEN** a release failed and is started again without a new commit
- **THEN** the same green build is released, and nothing is tested or built
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_after_a_failed_release_the_same_build_is_released_again`

#### Scenario: A file that moves away is a change

- **WHEN** a file moves from one service to another
- **THEN** both services need a new build
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_file_that_moves_away_is_a_change`

#### Scenario: A build of another branch does not count

- **WHEN** the newest build was made from a commit that is not in the history of the checkout
- **THEN** a release and the CI use the newest build that is, and its changes count from there
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_build_of_another_branch_does_not_count`

#### Scenario: A new environment needs a new build

- **WHEN** a service gets settings in one more environment
- **THEN** its last build does not count until the CI has built it for that environment too
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_new_environment_needs_a_new_build`

#### Scenario: A web app has no image for a staging that is off
- **WHEN** `staging` is off and a web app and a Go service changed, and later `staging` is switched on
- **THEN** the build holds the web app for `dev` only and the service for both, a second run builds nothing, a promotion of the web app is refused and names the step, and the next run after the switch builds the web app for both
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_has_no_image_for_a_staging_that_is_off`
