## MODIFIED Requirements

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
