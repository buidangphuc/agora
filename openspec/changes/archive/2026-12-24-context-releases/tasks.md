## 1. Release files and environment

- [x] 1.1 [unit] Red tests for the release files, the pinned settings and the manifests of `dev`
- [x] 1.2 `deploy.py`, the two ApplicationSets, the settings of `dev`, `dev-cluster-up`
- [x] 1.3 `secrets.existingSecret` in the chart, generated key of `identity`

## 2. Waiting

- [x] 2.1 [unit] Red tests: reasons, a stuck older sync, a failed release
- [x] 2.2 `deploy.py` waits for the exact release and stops a sync that blocks

## 3. Proof on kind

- [x] 3.1 `audit`, `growth`, `identity` and `edge` run in `agora-dev`; a login call passes the gateway and identity
- [x] 3.2 A new image of `promotion` restarts only `promotion`; a published setting restarts nothing; the release of `audit` restarts only `audit`
- [x] 3.3 A broken image fails, the old pod keeps serving, and the next good release works
- [x] 3.4 After a new cluster every context returns with the released version, without a build

## 4. Documents

- [x] 4.1 READMEs, plan, feature manifest and floor
