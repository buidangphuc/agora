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

- [ ] 5.1 The CI builds all contexts and `dev` does not change
- [ ] 5.2 A deploy runs no test and no build, and only the pods of its context restart
- [ ] 5.3 A context without a green build is refused
- [ ] 5.4 `admin` runs in `staging` with the addresses of `staging`; the Go services have the tags of `dev`
- [ ] 5.5 A rollback works
- [ ] 5.6 After the merge, in Gitea: a merge starts `ci` and deploys nothing; the form `deploy` starts while `ci` runs
