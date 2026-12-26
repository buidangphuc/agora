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

- [x] 5.1 The form switches `staging` on; `platform audit growth identity edge` are released there, every service with `ENV=staging`, and the migration Jobs succeed the first time
  Evidence: 2026-12-26, in Gitea on `main` at 24d3552d2: the form `switch` switched `staging` on in 20 s, the form `deploy` released `platform` in 45 s and the four contexts in two calls of 35 s and 80 s; all five services with `ENV=staging`, every migration Job completed the first time.
- [x] 5.2 A user registered through `api.dev.localtest.me` can log in there and is refused by `api.staging.localtest.me`
  Evidence: 2026-12-25, the user of `dev` gets 200 there and 401 in `staging`, and the other way round.
- [x] 5.3 The Postgres pod of `staging` is deleted; a user registered there can still log in
  Evidence: 2026-12-25, the pod was deleted, a new one came, and the same user logged in.
- [x] 5.4 `kubectl auth can-i get secret/identity-env -n agora-staging --as system:serviceaccount:agora-dev:default` answers no; the Postgres of `staging` refuses the password of `dev`; the key ids of the two JWKS differ
  Evidence: 2026-12-25, `can-i` says no, the password of `dev` fails in `staging`, the key ids are `dev` and `staging`, and no password is the same.
- [x] 5.5 Off: one commit, no running pod in `agora-staging`, claims, Secrets and release files stay, no pod of `dev` restarts. On again: the same image tags and the same user
  Evidence: 2026-12-25, off in 4 s with one commit, on in 43 s; claims, Secrets and the pods of `dev` untouched, same tags, same user.
- [x] 5.6 Off is refused while a release is pending; a deploy to `staging` while it is off switches it on and ends healthy with running pods
  Evidence: 2026-12-25, off refused twice (while a release ran and after it was cut off); a deploy of `growth` while off switched `staging` on and was healthy in 28 s.
- [x] 5.7 Publishing after a switch leaves the state as it is
  Evidence: 2026-12-25, a release published `infra/gitops` with `running: false` in the repository, and `staging` stayed on.
- [x] 5.8 Memory of the kind node: `dev` alone, both on, `staging` off (plan, section 10)
  Evidence: 2026-12-25, kind node 2.01 GiB with `dev`, 2.53 GiB with both, 2.14 GiB with `staging` off; plan, section 10.
