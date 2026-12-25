## ADDED Requirements

### Requirement: The recommendation workloads are kept but not deployed

The manifests of `recsys` and nearline SHALL stay in `infra/gitops/platform/recsys`, and no environment deploys them. Qdrant SHALL stay in `infra/gitops/platform/infra`, where a preview
can ask for it.

#### Scenario: Nothing deploys recsys, and a preview can ask for Qdrant

- **WHEN** the stores a preview can ask for and the paths of the ApplicationSets are read
- **THEN** Qdrant is one of the stores, and the check fails when a folder of machine learning is one too
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_nothing_deploys_the_ml_data_and_monitoring_folders`

## REMOVED Requirements

### Requirement: The recommendation images are published to the local registry

**Reason**: The image script and its list are deleted.

**Migration**: Whoever deploys these manifests publishes the images `agora-featurestore` and `agora-recsys` first.

### Requirement: The new workloads are registered with ArgoCD

**Reason**: The Applications of `infra/gitops/apps` are deleted.

**Migration**: See the added requirement.
