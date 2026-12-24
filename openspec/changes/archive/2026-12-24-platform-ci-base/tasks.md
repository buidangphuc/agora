## 1. Gitea and its writer

- [x] 1.1 [unit] Red tests for the container, the password, the writer, the publish and the poller
- [x] 1.2 `tools/devenv/gitea.py`: `up`, `connect`, `publish`, `mirror`, `down`, `status`
- [x] 1.3 `bootstrap-gitea.sh`, `publish-gitops.sh`, the Makefile and `agora_env.py` use it; `cluster-down` keeps Gitea and the registry

## 2. Runner

- [x] 2.1 [unit] Red tests for the runner settings, the launchd files and the missing binary
- [x] 2.2 `runner-install` and `runner-uninstall`; workflow `runner-check`

## 3. Proof on the machine

- [x] 3.1 A merge on `main` starts `runner-check`, and the job finds Docker and the toolchains
- [x] 3.2 A commit deploys a small demo application, a second one updates it, a broken version leaves the old pod serving, and a commit rolls it back; after `cluster-down` and a new cluster the same release is Healthy without a build
- [x] 3.3 The preview files written by `agora_env.py` create and remove a preview environment (Postgres only; no full `preview up` was run)

## 4. Documents

- [x] 4.1 README of `infra/cluster`, project facts, feature manifest and floor
