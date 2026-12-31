# local-ci-platform Specification

## Purpose
The local stand-in for hosted git and CI: where Gitea runs, who may write to it, how a merge on GitHub reaches it, and how its runner
executes jobs on this machine.

## Requirements

### Requirement: The git host outlives the cluster

Gitea SHALL run as a container outside kind, with its data and its configuration on Docker volumes, as a non-root user and with a pinned
version that has workflow forms and concurrency groups (1.26 or later). The host SHALL reach it on a loopback port only. The cluster SHALL
reach it under `gitea-http.gitea.svc.cluster.local:3000`. Stopping or deleting the cluster SHALL keep Gitea and the image registry.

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

- **WHEN** `make cluster-delete CONFIRM=marketplace` runs
- **THEN** it deletes the kind cluster and no container or volume of Gitea or the registry
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_deleting_the_cluster_keeps_gitea_and_the_registry`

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

### Requirement: Stopping the cluster keeps its data

`make -C infra/cluster cluster-down` SHALL stop the container of the kind node and SHALL NOT remove it, so that claims, Secrets, releases and databases stay. `cluster-up` SHALL start a stopped cluster again and SHALL NOT
create a second one. They SHALL go on only after the node reported ready since the start of its container, and SHALL fail with the name of the log to read when it does not. Every `kubectl` call of the start SHALL name the local cluster.
`cluster-down` SHALL say that a prune of Docker removes the stopped node. When the list of clusters cannot be read, `cluster-down` and the start SHALL fail and SHALL NOT take the cluster for a missing one.
Only `cluster-delete` SHALL delete the cluster. Without `CONFIRM=marketplace` it SHALL refuse and say what is lost.

#### Scenario: Stopping the cluster keeps its node

- **WHEN** `make cluster-down` runs, also a second time
- **THEN** only the container of the node is stopped, nothing is deleted, and the output warns about a prune of Docker
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_stopping_the_cluster_keeps_its_node`

#### Scenario: Stopping without a cluster is no error

- **WHEN** `make cluster-down` runs and there is no cluster
- **THEN** it says so and changes nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_stopping_without_a_cluster_is_no_error`

#### Scenario: An unknown list of clusters is an error

- **WHEN** `make cluster-down` or the bootstrap runs and `kind` cannot list the clusters
- **THEN** it fails with the message of `kind`, does not say that there is no cluster, and stops, starts and creates none
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_an_unknown_list_of_clusters_is_an_error`

#### Scenario: A stopped cluster is started again

- **WHEN** the bootstrap runs with a stopped cluster, and then again
- **THEN** the first run starts the node, the second does not, and neither creates a cluster
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_a_stopped_cluster_is_started_again`

#### Scenario: A new cluster is created once

- **WHEN** the bootstrap runs and there is no cluster
- **THEN** one cluster is created
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_a_new_cluster_is_created_once`

#### Scenario: A started node is waited for

- **WHEN** the API refuses the connection, or the node is not ready or shows its state from before the stop
- **THEN** nothing is applied until the node reports ready again, and when it never does the run fails and names the log
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_a_started_node_is_waited_for`

#### Scenario: The start uses only the local cluster

- **WHEN** the bootstrap calls `kubectl`
- **THEN** every call names the context `kind-marketplace`
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_the_start_uses_only_the_local_cluster`

#### Scenario: Deleting the cluster needs its name

- **WHEN** `make cluster-delete` runs without `CONFIRM=marketplace`
- **THEN** it fails, names what is lost and the command that keeps it, and deletes nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_deleting_the_cluster_needs_its_name`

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

### Requirement: The Go cache of the CI has a limit

After its checks, red or green, the job `go` SHALL delete the build results that were not used for the longest time until at most 5 GB stay. It SHALL touch only a cache in the cache volume of the CI.

#### Scenario: The Go cache stays below its limit

- **WHEN** the build results take more than the limit after a job
- **THEN** those that were not used for the longest time go, the others stay, and the log says how much went
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_the_go_cache_loses_what_was_not_used_for_the_longest_time`

#### Scenario: The cache of a person is not touched

- **WHEN** the checks of Go run outside a container of the CI
- **THEN** no build result is deleted
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_only_the_cache_of_the_ci_is_trimmed_also_after_a_red_part`
