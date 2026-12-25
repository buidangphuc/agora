## MODIFIED Requirements

### Requirement: The flag server is deployed via GitOps

The system SHALL deploy the Flipt flag server through GitOps to the namespace of each preview
that runs it (the manifest `infra/gitops/platform/infra/flipt.yaml`, reconciled by the
ApplicationSet `e2e-infra`), with a Kubernetes Service exposing its gRPC and HTTP
ports and a persistent flag store.

#### Scenario: ArgoCD reconciles Flipt as shared infra

- **WHEN** a preview that names `infra/flipt.yaml` is synced by ArgoCD
- **THEN** a `flipt` Deployment and Service exist in the namespace of the preview, and the
  Service resolves as `flipt` on its gRPC and HTTP ports; the check fails when the manifest names a namespace
- **VERIFIED BY**: `infra/gitops/tests/test_e2e_preview_manifests.py` `test_flipt_serves_both_ports_in_any_namespace_and_keeps_its_flags`

#### Scenario: The deployed flag store is persistent

- **WHEN** the Flipt pod is rescheduled or restarted in the cluster
- **THEN** its flag store is backed by a PersistentVolumeClaim, so saved flags and their
  state are retained across pod restarts
- **VERIFIED BY**: `infra/gitops/tests/test_e2e_preview_manifests.py` `test_flipt_serves_both_ports_in_any_namespace_and_keeps_its_flags`
