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

- [ ] 5.1 Two environment folders give two sets of Applications; a commit to one `state.yaml` changes only `running` of that environment, at the same `configRevision`
- [ ] 5.2 `make cluster-up` and a release of `platform audit growth identity edge admin`; Postgres keeps its data after its pod is deleted
- [ ] 5.3 `https://admin.dev.localtest.me` accepts the generated admin
- [ ] 5.4 A preview still works beside `dev`
