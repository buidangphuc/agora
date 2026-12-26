## 1. CI

- [x] 1.1 [unit] Red tests: a build is kept, only what changed, a red context, one name per environment, a web app per environment
- [x] 1.2 `tools/devenv/ci.py` and `pipeline.py ci`

## 2. Release

- [x] 2.1 [unit] Red tests: refused without a green build, the same build again, a new environment, promotion of a web app, promotion after a rollback
- [x] 2.2 `deploy.py` takes the build and tests and builds nothing

## 3. Workflows and runners

- [x] 3.1 [unit] Red tests, then `ci.yaml`, one job per form, two runners
- [x] 3.2 Every context and `platform` are `manual`; `admin` in `staging`

## 4. Documents

- [x] 4.1 READMEs, runbooks, skill, plan, feature manifest and floor

## 5. Proof on kind

- [x] 5.1 The CI builds all contexts and `dev` does not change
  Evidence: 2026-12-26, commit 7e34b696d: 15 min 35 s for all contexts; pods of both environments and the head of `ci/gitops` were the same before and after. `growth` was red once, because the Redpanda of a test was not ready within 60 s on a busy machine; the other contexts got their builds, and the next run built only `growth` in 92 s.
- [x] 5.2 A deploy runs no test and no build, and only the pods of its context restart
  Evidence: 2026-12-26, `audit` in 28 s, only its pods are new; `growth`, `identity`, `edge` and `admin` in one call in 26 s.
- [x] 5.3 A context without a green build is refused
  Evidence: 2026-12-26, `deploy.py dev admin` while the CI ran: refused in 1.4 s with the name of the context, no commit in `ci/gitops`.
- [x] 5.4 `admin` runs in `staging` with the addresses of `staging`; the Go services have the tags of `dev`
  Evidence: 2026-12-26, five contexts promoted in 35 s; the five Go services have equal tags under `dev/` and `staging/`, `admin` has two; its login page names `api.staging.localtest.me` in `staging` and `api.dev.localtest.me` in `dev`.
- [x] 5.5 A rollback works
  Evidence: 2026-12-26, `audit` in `dev` back to the release from before the builds in 25 s, started while the CI tested and built the same context, and forward again in 27 s.
- [x] 5.6 After the merge, in Gitea: a merge starts `ci` and deploys nothing; the form `deploy` starts while `ci` runs
  Evidence: 2026-12-26, main 5fbeffc3b: the merge started `ci`, which found no new build to make, and no pod and no release file changed. While the form `ci` built `growth`, the form `deploy` released `audit` and `edge` to `dev` in 15 s; `admin` went to `staging` by the form in 35 s.
