## ADDED Requirements

### Requirement: The checks of a branch run in clean containers

A third runner, `clean`, SHALL run each job of the checks in a container of its own that is removed at the end. The container SHALL have no Docker socket, no privileged mode and no folder of the host, SHALL be limited to 6 CPUs and 5 GB, and SHALL mount only the cache volume `agora-ci-cache`. It SHALL run one job at a time. It SHALL join the network `agora-ci`, which `gitea.py up` creates and Gitea joins.

#### Scenario: A job has no Docker socket

- **WHEN** the runners are installed
- **THEN** the clean runner has the capacity 1, its jobs run without the Docker socket and without privileged mode, with fixed limits and the cache volume as the only volume
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_jobs_of_the_clean_runner_get_a_container_without_the_docker_socket`

#### Scenario: Gitea joins the network of the jobs once

- **WHEN** `gitea.py up` runs with and without the network
- **THEN** it creates the network and connects Gitea only when they are missing
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_gitea_joins_the_network_of_the_jobs_once`

## MODIFIED Requirements

### Requirement: One runner on the host serves one repository

Three runners SHALL execute jobs: `mac` builds the images on the host, `mac-deploy` does everything on the host that writes to an environment, and `clean` runs the checks in containers. Each SHALL run one job at a time and SHALL be registered for `ci/agora` only. The runners and the poller SHALL start at login. Their environment SHALL contain the directories of the toolchains found at installation, because launchd passes none.

#### Scenario: The runner is limited to one repository and one job

- **WHEN** the runners are installed
- **THEN** each registration token is scoped to `ci/agora`, `mac` and `mac-deploy` run on the host with a folder of their own and the capacity 1, and `clean` runs its jobs in the Go image
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_runner_is_limited_to_one_repository_and_one_job`

#### Scenario: The background programs find the toolchains

- **WHEN** the launchd files of the runner and the poller are written
- **THEN** both start at login, their `PATH` holds the directory of every required tool, and neither holds the password
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_background_programs_find_the_toolchains`

#### Scenario: A missing runner program is named

- **WHEN** the runner is installed and a required program is missing
- **THEN** the command fails before it registers anything and names the program
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_missing_program_is_named`
