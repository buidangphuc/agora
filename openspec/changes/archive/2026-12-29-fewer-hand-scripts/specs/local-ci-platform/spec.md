## MODIFIED Requirements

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
