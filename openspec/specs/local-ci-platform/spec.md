# local-ci-platform Specification

## Purpose
The local stand-in for hosted git and CI: where Gitea runs, who may write to it, how a merge on GitHub reaches it, and how its runner
executes jobs on this machine.

## Requirements

### Requirement: The git host outlives the cluster

Gitea SHALL run as a container outside kind, with its data and its configuration on Docker volumes, as a non-root user and with a pinned
version that has workflow forms and concurrency groups (1.26 or later). The host SHALL reach it on a loopback port only. The cluster SHALL
reach it under `gitea-http.gitea.svc.cluster.local:3000`. Deleting the cluster SHALL keep Gitea and the image registry.

#### Scenario: Gitea is private to the machine and keeps its data

- **WHEN** `gitea.py up` starts Gitea
- **THEN** the container publishes its port on 127.0.0.1 only, mounts named volumes for data and configuration, runs a pinned rootless image of version 1.26 or later, and has registration switched off
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_gitea_is_private_to_the_machine_and_keeps_its_data`

#### Scenario: The cluster address of Gitea stays

- **WHEN** the manifest that connects the cluster to Gitea and the sources of the Applications are read
- **THEN** the Service `gitea-http` in the namespace `gitea` points to the container on port 3000, no Deployment or Ingress of Gitea is left, and every Application still names that Service
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_cluster_address_of_gitea_stays`

#### Scenario: A Gitea that does not answer is an error

- **WHEN** the container runs but Gitea does not answer within two minutes
- **THEN** the start fails, names the log to read, and creates no user or repository
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_gitea_that_does_not_answer_is_an_error`

#### Scenario: Deleting the cluster keeps Gitea and the registry

- **WHEN** `make cluster-down` runs
- **THEN** it deletes the kind cluster and no container or volume of Gitea or the registry
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_deleting_the_cluster_keeps_gitea_and_the_registry`

### Requirement: The Gitea password is generated and stays on the machine

The password of the Gitea user SHALL be generated on the first start and stored in a file that only its owner can read. It SHALL NOT appear in
the repository, in an argument of a process on the host, in a git address or in output. The cluster SHALL NOT receive it.

#### Scenario: The password is generated once and never shown

- **WHEN** the password is needed twice, and a write to Gitea runs
- **THEN** both uses get the same value from a file with mode 0600, and no command line, git address or output contains it
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_password_is_generated_once_and_never_shown`

### Requirement: One writer for the desired state

Every write to `ci/gitops` SHALL go through `write` of `tools/devenv/gitea.py`. A write SHALL describe its change as a function of the current tree, and
SHALL be applied again on the newer tree when another write was faster. It SHALL refuse a host that is not this machine.

#### Scenario: Two writers at the same time lose nothing

- **WHEN** another commit reaches Gitea between the clone and the push of a write
- **THEN** the write is applied again on top of it, and both changes are on `main`
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_two_writers_at_the_same_time_lose_nothing`

#### Scenario: A write without a change makes no commit

- **WHEN** a write leaves the tree as it is
- **THEN** no commit is made
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_write_without_a_change_makes_no_commit`

#### Scenario: A foreign host is refused

- **WHEN** the address of Gitea names another machine
- **THEN** the write stops before it runs git
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_foreign_host_is_refused`

### Requirement: A merge reaches Gitea without a call from GitHub

A poller SHALL copy `main` of the GitHub repository to `ci/agora` every minute. It SHALL push only when `main` moved, only that branch, and only forward.

#### Scenario: The poller copies a new main once

- **WHEN** `main` moved and the poller runs twice
- **THEN** the first run pushes the new commit, the second pushes nothing, and no other branch is copied
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_poller_copies_a_new_main_once`

#### Scenario: The poller never rewrites the copy

- **WHEN** `main` of `ci/agora` has a commit that GitHub does not have
- **THEN** the poller fails, says that the copy diverged, and leaves it unchanged
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_poller_never_rewrites_the_copy`

### Requirement: One runner on the host serves one repository

The runner SHALL execute jobs on the host, one at a time, and SHALL be registered for `ci/agora` only. The runner and the poller SHALL start at login. Their
environment SHALL contain the directories of the toolchains found at installation, because launchd passes none.

#### Scenario: The runner is limited to one repository and one job

- **WHEN** the runner is installed
- **THEN** its registration token is scoped to `ci/agora`, its capacity is 1 and its only label runs on the host
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_runner_is_limited_to_one_repository_and_one_job`

#### Scenario: The background programs find the toolchains

- **WHEN** the launchd files of the runner and the poller are written
- **THEN** both start at login, their `PATH` holds the directory of every required tool, and neither holds the password
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_the_background_programs_find_the_toolchains`

#### Scenario: A missing runner program is named

- **WHEN** the runner is installed and a required program is missing
- **THEN** the command fails before it registers anything and names the program
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_a_missing_program_is_named`
