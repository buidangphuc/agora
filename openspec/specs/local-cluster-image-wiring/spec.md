# local-cluster-image-wiring Specification

## Purpose
How images built by the local compose stack and the platform-gitops tree reach the local kind cluster: which image
and tag each app runs, how gitops content is published to the local Gitea without touching the agora repository, and
how single-writer volumes are rolled out.

## Requirements

### Requirement: Images reach the cluster through the pushed tag

The raw-manifest apps `platform/recsys`, `platform/featurestore`, `platform/team-analytics` and `platform/search-indexer`
SHALL NOT hardcode a tag on a `localhost:5001` image; each directory SHALL hold a `kustomization.yaml` whose `images[]`
entries name every such image, and its Application SHALL NOT force `directory` mode. The `newTag` of each entry SHALL equal
`images.<key>` of `envs/local/values.yaml`.

#### Scenario: No recsys manifest hardcodes a local tag

- **WHEN** the manifests of the raw-manifest apps are rendered with kustomize
- **THEN** no manifest file carries a `localhost:5001/...:<tag>` image, and every rendered image is `localhost:5001/<repo>` with the `newTag` of its kustomization
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_raw_apps_take_every_local_image_tag_from_their_kustomization`

#### Scenario: Kustomize tags follow the local values

- **WHEN** the local values and the kustomizations of the raw-manifest apps are read
- **THEN** each kustomization image tag equals the `images` value of its image key, and their Applications set no `directory`
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_kustomization_tags_equal_the_local_values`

### Requirement: The push list matches the compose images

`deploy/images/push-images.sh` SHALL list every key of `images:` in `envs/local/values.yaml`, each with the `image:` name a
compose service declares, and SHALL resolve the built image from `agora-<name>` or `<name>`.

#### Scenario: The push list names real compose images

- **WHEN** the push script, the compose files and the local values are read
- **THEN** every source image of the push list is an `image:` of the compose files, every values image key is on the list, and every repo a gitops manifest pulls from `localhost:5001` is on the list
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_push_list_names_compose_images_and_covers_every_pulled_repo`

### Requirement: Publishing gitops never commits to the agora repo

`make -C deploy gitops-push` and `gitea/bootstrap-gitea.sh` SHALL publish `platform-gitops/` to the local Gitea through
`gitea/publish-gitops.sh`, which SHALL work in a scratch clone, push only to the Gitea remote, and refuse a non-local host.

#### Scenario: gitops-push does not target origin

- **WHEN** the Makefile target, the bootstrap script and the publish script are read
- **THEN** none runs `git add`, `git commit` or `git push origin` inside the agora checkout, the target calls `publish-gitops.sh`, and the publish script pushes to a Gitea remote from a temporary clone
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_gitops_publish_never_commits_or_pushes_in_the_checkout`

### Requirement: A single-writer volume is never mounted by two pods

A Deployment in `platform-gitops` that mounts a `ReadWriteOnce` claim with one replica (team-analytics: DuckDB holds a
file lock on `analytics-data`) SHALL use the `Recreate` strategy, so a rolling update never starts a second pod that
cannot open the volume.

#### Scenario: A single-writer volume is replaced, not surged

- **WHEN** the Deployments of platform-gitops that mount a `ReadWriteOnce` claim are read
- **THEN** each one with a single replica uses the `Recreate` strategy, so a rollout never runs two pods on one volume
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_single_replica_deployment_on_a_single_writer_claim_is_recreated`

### Requirement: The broker keeps its topics across a restart

The Redpanda Deployment in `platform-gitops/platform/infra/redpanda.yaml` SHALL mount a `PersistentVolumeClaim` at its
data directory `/var/lib/redpanda/data`, so topics, records and consumer group offsets survive a pod or node restart;
topic provisioning by the `redpanda-init` hook alone is not enough because the hook runs only on an ArgoCD sync.

#### Scenario: The broker data dir is on a claim

- **WHEN** the Redpanda manifest of platform-gitops is read
- **THEN** the redpanda container mounts a volume at `/var/lib/redpanda/data` that is backed by a `PersistentVolumeClaim` declared in the same manifest, and the pod's `fsGroup` lets the `redpanda` user (gid 101) write it
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_redpanda_data_dir_is_on_a_claim_its_user_can_write`

### Requirement: Every cluster workload pulls an image the local registry can serve

The model-serving Deployments of `platform-gitops` (`modelserve-router`, `tei-embed`, `tei-rerank`) SHALL pull from
`localhost:5001` an image that `deploy/images/push-images.sh` pushes, with the tag set by the kustomization of their
app; the TEI pods run the compose stand-in `tei-fake`, which is built for the node's architecture.

#### Scenario: The modelserve images come from the local registry

- **WHEN** the modelserve app of platform-gitops is rendered with kustomize and the push script is read
- **THEN** every container image of modelserve-router, tei-embed and tei-rerank is a localhost:5001 repo that the push list ships, tei-embed and tei-rerank run tei-fake, and no image is pulled from ghcr.io or carries the `agora/` prefix
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_modelserve_runs_only_pushed_local_images`

### Requirement: Each gitops path has one owning Application

No two ArgoCD Applications in `platform-gitops/argocd/apps` SHALL sync the same source path, so every resource has one
owner and one app's unhealthy workload cannot hold another app's sync hooks.

#### Scenario: No two Applications sync the same path

- **WHEN** the Applications of platform-gitops are read
- **THEN** their source paths are pairwise distinct, and no path is a parent of another app's path when the parent app recurses into directories
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_no_two_applications_sync_the_same_path`

### Requirement: Third-party images are pinned

Every container and init container image in `platform-gitops` that is not built by the stack (not `localhost:5001`)
SHALL carry an explicit tag other than `latest`, so a withdrawn or moved upstream tag cannot turn a cached image into
an ImagePullBackOff and hold an ArgoCD sync hook.

#### Scenario: No third-party image floats on latest

- **WHEN** every manifest under platform-gitops/platform is read
- **THEN** each container and init container image outside localhost:5001 has a tag, the tag is not `latest`, and no image is `minio/mc`
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_no_third_party_image_floats`
