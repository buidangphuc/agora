# Runbook: rollback

Scope: a context in an environment on kind, `dev` or `staging` (write that name instead of `dev` below). A release is one file in the local Gitea, so a rollback is a commit there and nothing has to be reverted in this repository.

## One-line rollback
```bash
e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback
```
Or the form `rollback` at `http://localhost:3030/ci/agora/actions`. Both return to the healthy release before the current one, images and settings, and wait until it runs.

- The migration image stays the newest, because the schema never goes back.
- Only the running image and one older one are kept (`tools/devenv/old_images.py`). To go back further, revert the change on `main`: the CI builds and releases it. A rollback whose image is gone stops and changes nothing.
- When only the SQL differs from the release before, the command stops and changes nothing: a rollback does not undo SQL. Release a fix.
- After a rollback the form `deploy` releases the newest green build again. An `auto` context is left alone until a later merge changes it.
- A release that does not get healthy needs no rollback: `deploy.py` writes the last healthy release back by itself and fails. The same holds for a promotion to `staging` whose e2e is red (`docs/asdlc/release.md`, "Reading the end of a run").
- A rollback runs no e2e, also in `staging`. Check the changed flow by hand.
- A rollback in an environment that is off switches it on first. It is refused while the release `platform` there is not healthy.
- In `staging` a rollback is refused when the contracts of the older version do not fit those that stay. The message names the contexts that must go back too: name them in the same call, or in the field `further` of the form.
- A rollback in `dev` that does not get healthy stays `pending`. Do not repeat it: a second rollback goes back to the version you left. Release a good version with `deploy.py dev <context>`; until then a promotion of the context is refused.
- In `staging` a rollback and a promotion are refused while another context there is `pending`: name it in the same call.
- A rollback is refused while a database of the context is dirty: [failed-migration.md](failed-migration.md).
- Do not use `kubectl rollout undo`: ArgoCD reverts it (selfHeal).
- A release from before 2026-12-26 reads image names without an environment. A rollback to it works only while its migration image has the tag of the newest one (`infra/cluster/README.md`, "Releases from before the builds").
- A release from before the environment template cannot run any more: its commit has no environment folder to render, and the oldest ones also ask for old Secret names. Remove those release files once (`infra/cluster/README.md`, "Release files from before the template").

## The repair script of the release window
`contexts/ordering/order/scripts/repair_release_window.sql` marks SHIPPED and COMPLETED orders that an old pod of `order` handed over as delivered at their hand-over, and starts their auto complete. Run it on `order_db` once after the old pods are gone, and again after rolling forward from a rollback. It leaves alone orders that already have a delivery time and orders whose tracking code the system made (`CC` and ten digits): their parcel says when they are delivered.

## Drill
1. Note the version: `kubectl -n agora-dev get deploy <service> -o jsonpath='{.spec.template.spec.containers[0].image}'`.
2. Release a change of the context, then run the rollback.
3. The image is the one of step 1, `kubectl -n argocd get applications` shows the context Synced and Healthy, and `curl -k https://api.dev.localtest.me/healthz` prints `ok` (an empty 200 is ingress-nginx, not the gateway).
4. Fill in the log.

## Drill log
The drills of 2026-10-11 used the canary of the old staging, which is deleted; they are in the git history of this file.

| Date | Operator | Context | From | To | Time | Result |
|---|---|---|---|---|---|---|
| 2026-12-31 | Claude | shipping | sha-a256cd8b2946 | sha-807bf80373c5, then forward again | not measured | Healthy both times. The first try was refused because of a bug in the look at the registry, fixed the same day |
