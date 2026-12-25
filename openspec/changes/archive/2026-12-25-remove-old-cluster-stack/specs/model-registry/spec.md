## ADDED Requirements

### Requirement: The registry manifests are cluster-internal

The gitops repo SHALL contain `platform/mlflow` manifests, which no environment deploys today. The manifests SHALL define a ClusterIP Service on port 5050, a `postgres-mlflow` backend, and SHALL define no Ingress. Database and S3 credentials SHALL come from Vault references, never as literals in a manifest.

#### Scenario: No ingress is rendered
- **WHEN** `kustomize build infra/gitops/platform/mlflow` is rendered
- **THEN** the output contains zero resources of kind `Ingress` and exactly one Service of type ClusterIP exposing port 5050
- **VERIFIED BY**: `infra/gitops/tests/test_mlflow_manifests.py::test_no_ingress_clusterip_only`

#### Scenario: Manifests without a literal secret
- **WHEN** the rendered manifests are scanned for `password`, `secret` and `access_key` values
- **THEN** every such value is a reference to a Secret or ExternalSecret and a literal credential string fails the test
- **VERIFIED BY**: `infra/gitops/tests/test_mlflow_manifests.py::test_credentials_from_vault_refs`

## REMOVED Requirements

### Requirement: Registry is deployed cluster-internal through gitops

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `The registry manifests are cluster-internal`.
