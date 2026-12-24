## 1. Gitea and its writer

- [x] 1.1 [unit] Red tests for the container, the password, the writer, the publish and the poller
- [x] 1.2 `tools/devenv/gitea.py`: `up`, `connect`, `publish`, `mirror`, `down`, `status`
- [x] 1.3 `bootstrap-gitea.sh`, `publish-gitops.sh`, the Makefile and `agora_env.py` use it; `cluster-down` keeps Gitea and the registry

## 2. Runner

- [x] 2.1 [unit] Red tests for the runner settings, the launchd files and the missing binary
- [x] 2.2 `runner-install` and `runner-uninstall`; workflow `runner-check`

## 3. Proof on the machine

- [ ] 3.1 A merge on `main` starts `runner-check`, and the job finds Docker and the toolchains
- [ ] 3.2 After `cluster-down` and `cluster-up` the same tags are Healthy without a build, and the history of Gitea is complete
- [ ] 3.3 `preview up` works

## 4. Documents

- [x] 4.1 README of `infra/cluster`, project facts, feature manifest and floor
