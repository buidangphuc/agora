## Why

Each service is described up to five times for Kubernetes: an inline Application, a baseline copy, and staging and prod
overlays, 25 of which only set `ENV`. No cluster uses the overlays except the kind canary. The copies hid real gaps: by
their own config code, team-gateway, team-domain, team-identity, team-payment, team-promotion and team-verification
refuse to start with the settings the cluster gives them, and the network policies miss callers the context map declares.

## What Changes

- `platform-gitops/services/<svc>.yaml` is the one settings file of a service. One ApplicationSet with a git files
  generator serves them; the 16 inline Applications are deleted.
- `envs/local.yaml` and `envs/e2e.yaml` carry registry, `global.env`, policy switches and tags. The chart renders
  `global.env` in the container and in the migrate Job.
- The prod overlays, the ApplicationSet for real clusters, the raw-manifest overlays and the unused staging files are
  deleted. The staging canary on kind (team-gateway, team-frontend) stays.
- Values equal to a code default are deleted; the missing required keys, callers and 16 dead-letter topics are added.
- One test compares code, compose, values and Vault keys. `local-only-keys.yaml` is the reviewed list of exceptions.
- `deploy/images/images.sh` replaces `push-images.sh`, `release-tag.sh` and `services.map`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `deploy-runtime`: one settings file per service, environment files, agreement of code, compose and cluster settings.
- `local-cluster-image-wiring`: one image script and its list.
- `frontend-cookie-secure`, `referral-service`, `gateway-log-privacy`, `flag-trim`: scenarios that named deleted files.

## Impact

- `platform-gitops`, `deploy`, runbooks, the release skill. Tests in `team-promotion`, `team-referral`,
  `scripts/asdlc` and `platform-e2e`, `scripts/rollback.sh` and `scripts/devenv/agora_env.py` read the old paths.
- Rendered objects per service are equal to before except: the added keys, `global.env` in every container and migrate
  Job, the deleted defaults, and the hand-off log redaction annotation on the local buyer ingress.
- An existing kind cluster is recreated, not synced in place: the inline Applications and the generated ones share names.

## Non-goals

Renaming services or directories, generating Helm values from compose, deploying the seller and admin apps or team-eval,
and running a cluster. Turning the network policies on locally stays a separate decision (ADR-0010).

## Non-functional requirements

The manifest tests need `helm`, `yq` and `kubectl kustomize`, no cluster, and run in about a minute. A rollout keeps its
probes, sizing and migrate Job bounds.

## Data classification

No data is collected, stored, logged or sent. The new dead-letter topics can hold user and order ids, so they get the same
7 day retention as the existing ones.

## Threat model

- Secrets: the object storage keys of team-verification come from its Vault bag; a test fails on a secret in a values file.
- A mock adapter or the first-admin seed in a cluster: both are on the local-only list, and a test fails when a manifest sets one.
- Network: `allowFrom` grows by the callers the context map declares, so an enabled policy admits more pods than before, each named.
- The local buyer ingress now redacts the hand-off code in its access log.
