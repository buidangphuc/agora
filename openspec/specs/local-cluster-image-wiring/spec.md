# local-cluster-image-wiring Specification

## Purpose
How images built by the local compose stack and the gitops tree reach the local kind cluster: which image
and tag each app runs, how gitops content is published to the local Gitea without touching the agora repository, and
how single-writer volumes are rolled out.

## Requirements

### Requirement: Images reach the cluster through the pushed tag

The raw-manifest apps `platform/recsys`, `platform/featurestore`, `platform/analytics` and `platform/search-indexer`
SHALL NOT hardcode a tag on a `localhost:5001` image; each directory SHALL hold a `kustomization.yaml` whose `images[]`
entries name every such image, and its Application SHALL NOT force `directory` mode. The `newTag` of each entry SHALL equal
`images.<key>` of `envs/local.yaml`.

#### Scenario: No recsys manifest hardcodes a local tag

- **WHEN** the manifests of the raw-manifest apps are rendered with kustomize
- **THEN** no manifest file carries a `localhost:5001/...:<tag>` image, and every rendered image is `localhost:5001/<repo>` with the `newTag` of its kustomization
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_raw_apps_take_every_local_image_tag_from_their_kustomization`

#### Scenario: Kustomize tags follow the local values

- **WHEN** the local values and the kustomizations of the raw-manifest apps are read
- **THEN** each kustomization image tag equals the `images` value of its image key, and their Applications set no `directory`
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_kustomization_tags_equal_the_local_values`

### Requirement: Publishing gitops never commits to the agora repo

`make -C infra/cluster gitops-push` and `gitea/bootstrap-gitea.sh` SHALL publish `infra/gitops/` to the local Gitea through
`tools/devenv/gitea.py publish`, which SHALL work in a scratch clone, push only to the Gitea remote, and refuse a non-local host. It SHALL
keep the files that exist only in Gitea: the preview files `envs/e2e/initiatives/<id>/` and the release files `envs/<env>/releases/`.

#### Scenario: gitops-push does not target origin

- **WHEN** `infra/gitops` is published from a checkout whose tree has uncommitted changes
- **THEN** Gitea has the working tree of `infra/gitops`, files deleted there are gone, and the commits, the index and the remote of the checkout are unchanged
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
`localhost:5001` an image that `infra/cluster/images/images.sh` pushes, with the tag set by the kustomization of their
app; the TEI pods run the compose stand-in `tei-fake`, which is built for the node's architecture.

#### Scenario: The modelserve images come from the local registry

- **WHEN** the modelserve app of gitops is rendered with kustomize and the image list is read
- **THEN** every container image of modelserve, tei-embed and tei-rerank is a localhost:5001 repo that the push list ships, tei-embed and tei-rerank run tei-fake, and no image is pulled from ghcr.io or carries the `agora/` prefix
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_modelserve_runs_only_pushed_local_images`

### Requirement: Each gitops path has one owning Application

No two ArgoCD Applications in `infra/gitops/apps` SHALL sync the same source path, so every resource has one
owner and one app's unhealthy workload cannot hold another app's sync hooks.

#### Scenario: No two Applications sync the same path

- **WHEN** the Applications of gitops are read
- **THEN** their source paths are pairwise distinct, and no path is a parent of another app's path when the parent app recurses into directories
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_no_two_applications_sync_the_same_path`

### Requirement: Third-party images are pinned

Every container and init container image in `gitops` that is not built by the stack (not `localhost:5001`)
SHALL carry an explicit tag other than `latest`, so a withdrawn or moved upstream tag cannot turn a cached image into
an ImagePullBackOff and hold an ArgoCD sync hook.

#### Scenario: No third-party image floats on latest

- **WHEN** every manifest under infra/gitops/platform is read
- **THEN** each container and init container image outside localhost:5001 has a tag, the tag is not `latest`, and no image is `minio/mc`
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_no_third_party_image_floats`

### Requirement: One image script reads the image list of the local environment

`infra/cluster/images/images.sh` SHALL be the only script that tags and pushes images, and `images:` of `envs/local.yaml` SHALL be its list. The key is the repository in the local registry, `agora-<unit>` for every unit, and the chart SHALL pull that repository; compose builds it as `<key>:local` unless `imageSources` of the same file names another image. `images.sh push` SHALL write a content tag to the local environment, and `images.sh release` SHALL write a commit tag to staging, for the images staging deploys, or to local. The script SHALL refuse any other environment, and SHALL refuse a release from a dirty tree.

#### Scenario: The push list names real compose images

- **WHEN** `images` and `imageSources` of `envs/local.yaml`, the compose files and the manifests are read
- **THEN** every source image is an `image:` of the compose files, and every repository a manifest or a service pulls from `localhost:5001` is on the list
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_push_list_names_compose_images_and_covers_every_pulled_repo`

#### Scenario: The image script plans exactly the list of the values file

- **WHEN** `images.sh push` and `images.sh release` run with `DRY_RUN=1`, and `release` runs with `RELEASE_ENV=prod`
- **THEN** the first plans every entry of the list, the second only the images of `envs/staging/values.yaml`, and the third is rejected with exit code 2
- **VERIFIED BY**: `infra/gitops/tests/test_local_image_wiring.py` `test_image_script_plans_exactly_the_list_of_the_values_file`

### Requirement: The smoke run uses the kind cluster of this machine

`make -C infra/cluster smoke` and `smoke-staging` SHALL run the `@smoke` scenarios through `infra/cluster/smoke.sh`. The script
SHALL name the kube context `kind-marketplace` in every cluster call and SHALL refuse to run when that context is missing or its
API server is not on loopback. For the length of the run it SHALL forward `qdrant` and `valkey` to free loopback ports, and the
gateway of the environment to `localhost:8080`, the address the buyer image sends its tracking to. It SHALL refuse to run when
that port is in use, and SHALL close every forward when it ends. It SHALL need no admin account. The browser SHALL open the buyer
app over `https`, because the checkout needs a secure context and `staging` sets `Secure` cookies, and SHALL pause between
actions so that one user stays under the default per-user rate limit of the gateway.

#### Scenario: The smoke run forwards its stores and closes them

- **WHEN** the smoke script runs for `local`, then for `staging`
- **THEN** the suite gets the `https` address of the buyer app and the addresses of the forwarded `qdrant` and `valkey`, the gateway of that environment is on port 8080, the browser pauses 500 ms between actions, and no forward is left after the run
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_the_stores_and_the_gateway_are_forwarded_for_the_run_only`

#### Scenario: The smoke run refuses another cluster

- **WHEN** the context `kind-marketplace` is missing, or its API server is not on this machine
- **THEN** the script exits non-zero, opens no forward and starts no scenario
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_another_cluster_is_refused`

#### Scenario: The smoke run refuses a busy tracking port

- **WHEN** something already listens on `localhost:8080`
- **THEN** the script exits non-zero, names the port and starts no scenario
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_a_busy_browser_port_is_refused`

#### Scenario: A red smoke scenario fails the smoke run

- **WHEN** a scenario of the suite fails
- **THEN** the script exits non-zero and no forward is left
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_a_red_suite_fails_the_target_and_closes_the_forwards`
