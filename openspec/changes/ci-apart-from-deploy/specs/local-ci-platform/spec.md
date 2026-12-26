## MODIFIED Requirements

### Requirement: One runner on the host serves one repository

Two runners SHALL execute jobs on the host, `mac` for the CI and `mac-deploy` for everything that writes to an environment. Each SHALL run one job at a time and SHALL be registered for `ci/agora` only. The runners and the poller SHALL start at login. Their
environment SHALL contain the directories of the toolchains found at installation, because launchd passes none.

#### Scenario: The runner is limited to one repository and one job

- **WHEN** the runners are installed
- **THEN** each registration token is scoped to `ci/agora`, each has a folder of its own, the capacity 1 and one label that runs on the host
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_runner_is_limited_to_one_repository_and_one_job`

#### Scenario: The background programs find the toolchains

- **WHEN** the launchd files of the runner and the poller are written
- **THEN** both start at login, their `PATH` holds the directory of every required tool, and neither holds the password
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_background_programs_find_the_toolchains`

#### Scenario: A missing runner program is named

- **WHEN** the runner is installed and a required program is missing
- **THEN** the command fails before it registers anything and names the program
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_missing_program_is_named`
