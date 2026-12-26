## ADDED Requirements

### Requirement: Stopping the cluster keeps its data

`make -C infra/cluster cluster-down` SHALL stop the container of the kind node and SHALL NOT remove it, so that claims, Secrets, releases and databases stay. `cluster-up` and `preview-cluster-up` SHALL start a stopped cluster again and SHALL NOT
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

## MODIFIED Requirements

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
