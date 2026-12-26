# local-cluster-image-wiring Specification

## Purpose
How images built by the local compose stack and the gitops tree reach the local kind cluster: which image
and tag each app runs, how gitops content is published to the local Gitea without touching the agora repository, and
how single-writer volumes are rolled out.

## Requirements

### Requirement: Publishing gitops never commits to the agora repo

`make -C infra/cluster gitops-push` and `gitea/bootstrap-gitea.sh` SHALL publish `infra/gitops/` to the local Gitea through
`tools/devenv/gitea.py publish`, which SHALL work in a scratch clone, push only to the Gitea remote, and refuse a non-local host. It SHALL
keep the files that exist only in Gitea: the preview files `envs/e2e/initiatives/<id>/` and the release files `envs/<env>/releases/`. It SHALL also
keep the value that the state of an environment, `envs/<env>/state.yaml`, has in Gitea.

#### Scenario: gitops-push does not target origin

- **WHEN** `infra/gitops` is published from a checkout whose tree has uncommitted changes
- **THEN** Gitea has the working tree of `infra/gitops` apart from what publishing keeps, files deleted there are gone, and the commits, the index and the remote of the checkout are unchanged
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_gitops_publish_never_commits_or_pushes_in_the_checkout`

#### Scenario: Publishing keeps the files that exist only in Gitea

- **WHEN** Gitea has a preview file and a release file, and `infra/gitops` is published
- **THEN** both files are still there
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_publishing_keeps_preview_and_release_files`

### Requirement: A single-writer volume is never mounted by two pods

A Deployment in `gitops` that mounts a `ReadWriteOnce` claim with one replica (analytics: DuckDB holds a
file lock on `analytics-data`) SHALL use the `Recreate` strategy, so a rolling update never starts a second pod that
cannot open the volume.

#### Scenario: A single-writer volume is replaced, not surged

- **WHEN** the Deployments of gitops that mount a `ReadWriteOnce` claim are read
- **THEN** each one with a single replica uses the `Recreate` strategy, so a rollout never runs two pods on one volume
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_single_replica_deployment_on_a_single_writer_claim_is_recreated`

### Requirement: The broker keeps its topics across a restart

The Redpanda Deployment in `infra/gitops/platform/infra/redpanda.yaml` SHALL mount a `PersistentVolumeClaim` at its
data directory `/var/lib/redpanda/data`, so topics, records and consumer group offsets survive a pod or node restart;
topic provisioning by the `redpanda-init` hook alone is not enough because the hook runs only on an ArgoCD sync.

#### Scenario: The broker data dir is on a claim

- **WHEN** the Redpanda manifest of gitops is read
- **THEN** the redpanda container mounts a volume at `/var/lib/redpanda/data` that is backed by a `PersistentVolumeClaim` declared in the same manifest, and the pod's `fsGroup` lets the `redpanda` user (gid 101) write it
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_redpanda_data_dir_is_on_a_claim_its_user_can_write`

### Requirement: Every cluster workload pulls an image the local registry can serve

The model-serving Deployments of `gitops` (`modelserve`, `tei-embed`, `tei-rerank`) SHALL pull from
`localhost:5001` an image that the compose files build under the same name, with the tag set by the kustomization of their
app; the TEI pods run the compose stand-in `tei-fake`, which is built for the node's architecture.

#### Scenario: The modelserve images come from the local registry

- **WHEN** the modelserve app of gitops is rendered with kustomize and the compose files are read
- **THEN** every container image of modelserve, tei-embed and tei-rerank is a localhost:5001 repository that compose builds, tei-embed and tei-rerank run tei-fake, and no image is pulled from ghcr.io or carries the `agora/` prefix
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_modelserve_runs_only_images_that_compose_builds`

### Requirement: Third-party images are pinned

Every container and init container image in `gitops` that is not built by the stack (not `localhost:5001`)
SHALL carry an explicit tag other than `latest`, so a withdrawn or moved upstream tag cannot turn a cached image into
an ImagePullBackOff and hold an ArgoCD sync hook.

#### Scenario: No third-party image floats on latest

- **WHEN** every manifest under infra/gitops/platform is read
- **THEN** each container and init container image outside localhost:5001 has a tag, the tag is not `latest`, and no image is `minio/mc`
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_no_third_party_image_floats`

### Requirement: Raw manifests take their image tags from a kustomization

The raw-manifest apps `platform/recsys`, `platform/featurestore`, `platform/analytics` and `platform/search-indexer`
SHALL NOT hardcode a tag on a `localhost:5001` image; each directory SHALL hold a `kustomization.yaml` whose `images[]`
entries name every such image with its tag.

#### Scenario: No recsys manifest hardcodes a local tag

- **WHEN** the manifests of the raw-manifest apps are rendered with kustomize
- **THEN** no manifest file carries a `localhost:5001/...:<tag>` image, and every rendered image is `localhost:5001/<repo>` with the `newTag` of its kustomization; the check fails for a file with a tag of its own
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_raw_apps_take_every_local_image_tag_from_their_kustomization`
