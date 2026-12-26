## 1. Template

- [x] 1.1 [unit] Red tests: folders, ApplicationSets, namespaces, switched-off environment, stores chart
- [x] 1.2 `running` and the waiting migration Job in `infra/gitops/chart`, the chart in `infra/gitops/platform`, the claim of Postgres
- [x] 1.3 `infra/gitops/environments/appsets.yaml`, `envs/common.yaml`, `envs/dev`, the root Application, `make cluster-up`

## 2. Secrets

- [x] 2.1 [unit] Red tests: keys of an environment, keys that nobody can generate, a first admin only in `dev`
- [x] 2.2 `infra/cluster/env-secrets.sh`

## 3. Releases

- [x] 3.1 [unit] Red tests: secrets first, web app with its addresses, missing address, changed address
- [x] 3.2 `deploy.py`, `pipeline.py`, both forms, `admin` in `dev`

## 4. Documents

- [x] 4.1 READMEs, runbooks, skills, feature manifest and floor

## 5. Proof on kind

- [x] 5.1 Two environment folders give two sets of Applications; a commit to one `state.yaml` changes only `running` of that environment, at the same `configRevision`
  Evidence: 2026-12-25, a trial branch of `ci/gitops` gave 4 Applications for `dev` and 3 for `staging`; one flip of `state.yaml` changed only `running` of the 3, at the same `configRevision`.
- [x] 5.2 `make cluster-up` and a release of `platform audit growth identity edge admin`; Postgres keeps its data after its pod is deleted
  Evidence: 2026-12-25, `cluster-up` in 2 min, the release in 15 min 36 s, all 8 Applications Healthy; after the Postgres pod was deleted the same user logged in.
- [x] 5.3 `https://admin.dev.localtest.me` accepts the generated admin
  Evidence: 2026-12-25, the generated password opens `/admin/cockpit` (200), a wrong one is refused.
- [ ] 5.4 A preview still works beside `dev`
  Open: the small form works: 6 Applications Healthy in 59 s beside `dev`, whose pods did not change. The full preview (search, web app, AI services) and its smoke run were not tried, because their local images were not on the machine.
