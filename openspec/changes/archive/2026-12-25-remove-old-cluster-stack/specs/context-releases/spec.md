## MODIFIED Requirements

### Requirement: Dev is an environment of its own

The environment `dev` SHALL run in the namespace `agora-dev` with its own stores and without the services of machine learning. A secret that
a service cannot start without SHALL be generated when the cluster is created, in the Secret `<service>-env` that the chart reads, and SHALL NOT be in Git.
An existing Secret SHALL keep its values.

#### Scenario: Dev services run the released image inside their own namespace

- **WHEN** each service with settings for `dev` is rendered
- **THEN** its containers and its migration Job run the tags of the release, every object is in `agora-dev`, and no address names another environment
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_dev_services_run_the_released_image_inside_their_own_namespace`

#### Scenario: The stores of dev exist

- **WHEN** the list of stores is read
- **THEN** every entry is a manifest of `infra/gitops/platform`
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_stores_of_dev_exist`

#### Scenario: Removing a release file keeps the stores

- **WHEN** the release file of the stores is removed
- **THEN** the ApplicationSet does not delete the stores
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_removing_a_release_file_keeps_the_stores`

#### Scenario: The secrets of dev are named, not committed

- **WHEN** the services of `dev` that own a database are rendered
- **THEN** the pod and the migration Job read the Secret `<service>-env` of the cluster, and no file of `dev` holds a private key or a database address
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_named_not_committed`

#### Scenario: The secrets of dev are generated once

- **WHEN** the secrets script runs on a cluster without Secrets, and again when they exist
- **THEN** the first run creates exactly the Secrets that the services of `dev` read, each with exactly the keys that `secrets.keys` of the service names, the random keys differ from each other, the second run creates none, and no value is printed
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_generated_once`
