## MODIFIED Requirements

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
