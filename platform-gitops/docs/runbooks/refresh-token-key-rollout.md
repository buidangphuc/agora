# Refresh token key rollout (team-identity)

team-identity refuses to start without `REFRESH_TOKEN_HMAC_SECRET` (at least 32 characters). On a cluster that already
runs team-identity, the key must be in Vault and in the Secret `team-identity-env` **before** the new image is published.

Sync waves do not give this order on an existing cluster: `vault-config` (wave 2) and `team-identity` (wave 4) are separate
auto-synced Applications, and one push updates both at the same time. The ExternalSecret reads Vault when it is created and
then every hour (`refreshInterval: 1h`, fixed in `charts/service/templates/secrets.yaml`). If it reads Vault before the key
is there, the new pods crash-loop for up to one hour.

## Steps

1. Put the key in Vault, with the team-identity image tag unchanged. Local cluster: `make -C deploy gitops-push` before
   `make -C deploy images`, then wait until the `vault-config` Application is Synced and its Job has finished
   (`kubectl -n vault logs job/vault-config --tail=1` prints `vault-config done.`). Any other environment: add
   `REFRESH_TOKEN_HMAC_SECRET`, a random value of its own, to `svc/team-identity/config` with `vault kv patch`, which
   keeps the other keys (`vault kv put` would drop them).
2. Refresh the Secret now instead of within the hour:
   `kubectl -n marketplace annotate externalsecret team-identity force-sync="$(date +%s)" --overwrite`
3. Check that the key arrived, without printing it. This must print `present`:
   `kubectl -n marketplace get secret team-identity-env -o go-template='{{if index .data "REFRESH_TOKEN_HMAC_SECRET"}}present{{else}}missing{{end}}'`
4. Publish the new team-identity image. When this is also its first outbox rollout, do steps 1 to 3 before step 1 of
   `outbox-first-rollout.md`, because that rollout scales the old pods to zero.

A new cluster needs none of this: no old Secret exists, and pods wait until the ExternalSecret has created one.

## If the new pods already crash-loop

The log names `REFRESH_TOKEN_HMAC_SECRET`. Do steps 1 to 3; a restarting container reads the Secret again, so the pods
recover at their next restart. With the default rolling update the old pod keeps serving meanwhile.
