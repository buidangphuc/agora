initiative: context-deploy

## Why

A deploy to `dev` tests, builds and releases in one job. So a release takes as long as its tests, a form waits for or cancels the run of a merge, and nobody can see that code is green without deploying it. The owner wants the usual
split: CI ends with an image, and a press of Deploy only writes its hash.

## What Changes

- A merge starts the workflow `ci`: it tests and builds the changed services, pushes one image name per environment (`dev/agora-order`, `staging/agora-order`) and writes the green build to the new Gitea repository `ci/builds`. It deploys nothing.
- `deploy.py` takes the green build and writes the release file. Without one it refuses the call and names the context.
- Nothing goes to `dev` by itself: every `ci.yaml` says `manual`, and so does `platform`. The automatic mode stays in the code as the second job of `ci`; one line in a `ci.yaml` switches it on for a context.
- A second runner, `mac-deploy`, does everything that writes to an environment, so a form starts at once while a build runs. The forms lose the jobs that stopped and restarted the automatic run.
- A web app is built once per environment, so it can be promoted. `admin` runs in `staging` too.

## Capabilities

### New Capabilities
- `context-builds`

### Modified Capabilities
- `context-releases`
- `local-ci-platform`

## Impact

`tools/devenv/{ci,deploy,pipeline,gitea}.py`, `.gitea/workflows`, the `ci.yaml` files, `infra/gitops/envs`, the runbooks. After the merge: `make -C infra/cluster ci-up` once (second runner, new repository), then one run of `ci`, which builds
every context, then one deploy of each context.

## Decisions

- **Builds live in a repository of their own, not in `ci/gitops`.** ArgoCD and the settings revision read `ci/gitops`; it keeps holding only what should run.
- **A release needs a build that covers the checked-out commit.** The alternative, the newest green build next to newer red code, mixes older code with newer settings. The price: while `main` is red for a context, only a rollback is possible there.
- **One name per environment, one build for Go** (owner, 2026-12-26). Building Go again for each environment would run code in `staging` that was never tried in `dev`. A web app has its addresses compiled in and needs a build per environment.
- **A promotion looks up the images by the ones that run in `dev`**, in a build that is not newer than that release, so that the addresses of a web app fit the settings of the promoted commit.
- **Two runners with one job each, not one runner with two**: a label then says which jobs may run beside each other, and releases stay one after another.
- **Staging is still reached only through `dev`.** The image exists earlier, the permission does not.

## Non-goals

- E2e in the environment before `healthy`: the next package, together with the rework of the e2e scenarios.
- CI on branches, `prod`, Python services, moving the web addresses to run time.

## Non-functional requirements

- A release of one context to `dev` runs no test and no Docker build.
- A form starts within seconds while the CI runs.

## Data classification

Commit ids and image tags. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Images of an environment | A release names an image whose tests failed | A build is written only after tests, build and push; `deploy.py` reads tags only from there |
| Shell of the runner | A context name with shell code in the form `ci` | The field is a list, reaches the command as an environment variable in quotes, and `pipeline.py` accepts only known contexts |
| Machine of the owner | A second runner without isolation | It serves the same repository only, and Gitea still listens on 127.0.0.1 |
