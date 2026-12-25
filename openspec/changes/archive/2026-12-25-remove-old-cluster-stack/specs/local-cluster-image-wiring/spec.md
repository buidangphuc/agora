## ADDED Requirements

### Requirement: Raw manifests take their image tags from a kustomization

The raw-manifest apps `platform/recsys`, `platform/featurestore`, `platform/analytics` and `platform/search-indexer`
SHALL NOT hardcode a tag on a `localhost:5001` image; each directory SHALL hold a `kustomization.yaml` whose `images[]`
entries name every such image with its tag.

#### Scenario: No recsys manifest hardcodes a local tag

- **WHEN** the manifests of the raw-manifest apps are rendered with kustomize
- **THEN** no manifest file carries a `localhost:5001/...:<tag>` image, and every rendered image is `localhost:5001/<repo>` with the `newTag` of its kustomization; the check fails for a file with a tag of its own
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_raw_apps_take_every_local_image_tag_from_their_kustomization`

## MODIFIED Requirements

### Requirement: Every cluster workload pulls an image the local registry can serve

The model-serving Deployments of `gitops` (`modelserve`, `tei-embed`, `tei-rerank`) SHALL pull from
`localhost:5001` an image that the compose files build under the same name, with the tag set by the kustomization of their
app; the TEI pods run the compose stand-in `tei-fake`, which is built for the node's architecture.

#### Scenario: The modelserve images come from the local registry

- **WHEN** the modelserve app of gitops is rendered with kustomize and the compose files are read
- **THEN** every container image of modelserve, tei-embed and tei-rerank is a localhost:5001 repository that compose builds, tei-embed and tei-rerank run tei-fake, and no image is pulled from ghcr.io or carries the `agora/` prefix
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_modelserve_runs_only_images_that_compose_builds`

## REMOVED Requirements

### Requirement: Images reach the cluster through the pushed tag

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `Raw manifests take their image tags from a kustomization`.

### Requirement: Each gitops path has one owning Application

**Reason**: The Applications of `infra/gitops/apps` are deleted.

**Migration**: Each environment has one ApplicationSet for its stores and one for its services.

### Requirement: One image script reads the image list of the local environment

**Reason**: `images.sh` served only the deleted `marketplace` stack and the old staging.

**Migration**: `tools/devenv/deploy.py` and `agora_env.py preview up` tag and push the images they release.

### Requirement: The smoke run uses the kind cluster of this machine

**Reason**: `smoke.sh` ran against the deleted `marketplace` stack and the old staging.

**Migration**: `agora_env.py preview e2e <id>` runs `@smoke` on a cluster.
