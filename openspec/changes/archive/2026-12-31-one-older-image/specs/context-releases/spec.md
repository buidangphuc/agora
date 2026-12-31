## ADDED Requirements

### Requirement: One older image of every service stays
After every automatic release the registry and the cluster SHALL keep, for each service of each environment, the image that runs, the image of one older healthy release and the image of the newest build, and SHALL delete the other images of this repository. A release, a promotion or a rollback whose image is not in the registry SHALL fail before it changes anything. When the registry does not answer, the command SHALL go on with a warning.

#### Scenario: The running image and one older one stay

- **WHEN** a service had four healthy releases and the images are cleaned
- **THEN** the images of the newest two stay in the registry and the older ones go
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_the_running_image_and_one_older_one_stay`, `tools/asdlc/tests/test_old_images.py` `test_only_old_images_of_this_repository_go`

#### Scenario: The newest build waits for its release

- **WHEN** the CI built a service again and nobody released it yet
- **THEN** its image stays beside the running one and the older one
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_the_newest_build_waits_for_its_release`

#### Scenario: A cleaned registry can still promote

- **WHEN** a release is healthy in dev and staging never ran it
- **THEN** the images that the same build made for staging stay
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_a_release_of_dev_can_still_be_promoted`, `tools/asdlc/tests/test_old_images.py` `test_a_migration_image_from_a_build_that_was_never_healthy_can_be_promoted`

#### Scenario: Nothing is cleaned beside a build or without an answer

- **WHEN** a build or a release runs, the cluster does not answer, or no release is found
- **THEN** no image is deleted
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_nothing_is_deleted_while_the_ci_builds`, `tools/asdlc/tests/test_old_images.py` `test_a_cluster_that_does_not_answer_deletes_nothing`, `tools/asdlc/tests/test_old_images.py` `test_without_releases_nothing_is_deleted`

#### Scenario: A release to a deleted image changes nothing

- **WHEN** a release or a rollback needs an image that is not in the registry
- **THEN** the command fails, names the image, and no release file changes
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_a_release_whose_image_is_gone_is_refused`, `tools/asdlc/tests/test_old_images.py` `test_a_rollback_to_a_deleted_image_changes_nothing`, `tools/asdlc/tests/test_old_images.py` `test_a_service_without_a_database_can_go_back`
