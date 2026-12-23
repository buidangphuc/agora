## ADDED Requirements

### Requirement: One image script reads the image list of the local environment

`deploy/images/images.sh` SHALL be the only script that tags and pushes images, and `images:` of `envs/local.yaml` SHALL be its list. The key is the repository in the local registry; compose builds it as `<key>:local` unless `imageSources` of the same file names another image. `images.sh push` SHALL write a content tag to the local environment, and `images.sh release` SHALL write a commit tag to staging, for the images staging deploys, or to local. The script SHALL resolve a built image from `agora-<name>` or `<name>`, SHALL refuse any other environment, and SHALL refuse a release from a dirty tree.

#### Scenario: The push list names real compose images

- **WHEN** `images` and `imageSources` of `envs/local.yaml`, the compose files and the manifests are read
- **THEN** every source image is an `image:` of the compose files, and every repository a manifest or a service pulls from `localhost:5001` is on the list
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_push_list_names_compose_images_and_covers_every_pulled_repo`

#### Scenario: The image script plans exactly the list of the values file

- **WHEN** `images.sh push` and `images.sh release` run with `DRY_RUN=1`, and `release` runs with `RELEASE_ENV=prod`
- **THEN** the first plans every entry of the list, the second only the images of `envs/staging/values.yaml`, and the third is rejected with exit code 2
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_image_script_plans_exactly_the_list_of_the_values_file`

## MODIFIED Requirements

### Requirement: Images reach the cluster through the pushed tag

The raw-manifest apps `platform/recsys`, `platform/featurestore`, `platform/team-analytics` and `platform/search-indexer`
SHALL NOT hardcode a tag on a `localhost:5001` image; each directory SHALL hold a `kustomization.yaml` whose `images[]`
entries name every such image, and its Application SHALL NOT force `directory` mode. The `newTag` of each entry SHALL equal
`images.<key>` of `envs/local.yaml`.

#### Scenario: No recsys manifest hardcodes a local tag

- **WHEN** the manifests of the raw-manifest apps are rendered with kustomize
- **THEN** no manifest file carries a `localhost:5001/...:<tag>` image, and every rendered image is `localhost:5001/<repo>` with the `newTag` of its kustomization
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_raw_apps_take_every_local_image_tag_from_their_kustomization`

#### Scenario: Kustomize tags follow the local values

- **WHEN** the local values and the kustomizations of the raw-manifest apps are read
- **THEN** each kustomization image tag equals the `images` value of its image key, and their Applications set no `directory`
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_kustomization_tags_equal_the_local_values`

### Requirement: Every cluster workload pulls an image the local registry can serve

The model-serving Deployments of `platform-gitops` (`modelserve-router`, `tei-embed`, `tei-rerank`) SHALL pull from
`localhost:5001` an image that `deploy/images/images.sh` pushes, with the tag set by the kustomization of their
app; the TEI pods run the compose stand-in `tei-fake`, which is built for the node's architecture.

#### Scenario: The modelserve images come from the local registry

- **WHEN** the modelserve app of platform-gitops is rendered with kustomize and the image list is read
- **THEN** every container image of modelserve-router, tei-embed and tei-rerank is a localhost:5001 repo that the push list ships, tei-embed and tei-rerank run tei-fake, and no image is pulled from ghcr.io or carries the `agora/` prefix
- **VERIFIED BY**: `platform-gitops/tests/test_local_image_wiring.py` `test_modelserve_runs_only_pushed_local_images`

## REMOVED Requirements

### Requirement: The push list matches the compose images

**Reason**: `services.map` and the two scripts are replaced by one script and the image list of `envs/local.yaml`.

**Migration**: `make -C deploy images` and `make -C deploy release-tag` keep their names.
