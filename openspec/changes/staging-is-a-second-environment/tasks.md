## 1. Switch

- [x] 1.1 [unit] Red tests: publishing keeps the state, switch on and off, refusal, release to an environment that is off, automatic run
- [x] 1.2 `gitea.py`, `deploy.py`, `pipeline.py`
- [x] 1.3 [unit] The form `switch`
- [x] 1.4 [unit] Off during an automatic run, during a restore, and on during a deploy; stores left `pending` by a cancelled run

## 2. Staging

- [x] 2.1 [unit] Red tests: strict and without seed and mock data, claims, Secrets of its own, manual only
- [x] 2.2 `infra/gitops/envs/staging`, the `ci.yaml` files, the lists of the forms

## 3. Settings and stores before a release

- [x] 3.1 [unit] Red tests: required settings per environment, a missing one is named, no secret value in a settings file, unhealthy stores
- [x] 3.2 `tools/devenv/required_settings.py` and its use in `deploy.py`

## 4. Documents

- [x] 4.1 READMEs, runbooks, plan, feature manifest and floor

## 5. Proof on kind

- [ ] 5.1 The form switches `staging` on; `platform audit growth identity edge` are released there, every service with `ENV=staging`, and the migration Jobs succeed the first time
- [ ] 5.2 A user registered through `api.dev.localtest.me` can log in there and is refused by `api.staging.localtest.me`
- [ ] 5.3 The Postgres pod of `staging` is deleted; a user registered there can still log in
- [ ] 5.4 `kubectl auth can-i get secret/identity-env -n agora-staging --as system:serviceaccount:agora-dev:default` answers no; the Postgres of `staging` refuses the password of `dev`; the key ids of the two JWKS differ
- [ ] 5.5 Off: one commit, no running pod in `agora-staging`, claims, Secrets and release files stay, no pod of `dev` restarts. On again: the same image tags and the same user
- [ ] 5.6 Off is refused while a release is pending; a deploy to `staging` while it is off switches it on and ends healthy with running pods
- [ ] 5.7 Publishing after a switch leaves the state as it is
- [ ] 5.8 Memory of the kind node: `dev` alone, both on, `staging` off (plan, section 10)
