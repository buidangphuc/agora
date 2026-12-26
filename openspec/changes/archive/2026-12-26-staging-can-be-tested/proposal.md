initiative: context-deploy

## Why

The owner wants e2e to run in `staging` before a release counts as healthy (`plans/context-deploy/full-cluster-e2e.md`). Today no scenario can run there: the ingress serves a certificate that names no host of ours, so an https client refuses it;
nobody can sign in to the admin app; and the gateway limits a client to 20 requests a second.

## What Changes

- `cluster-up` makes a certificate authority on this machine once and a certificate for `<env>.localtest.me` and `*.<env>.localtest.me` of every environment. ingress-nginx serves it by default.
- `identity` in `staging` gets the seed of a first admin, with a generated password of its own.
- `staging` gets the gateway limits and the short deletion windows that the e2e stack on compose uses.

## Capabilities

### Modified Capabilities
- `context-releases`
- `deploy-runtime`
- `admin-bootstrap`

## Impact

`infra/cluster/ingress-cert.sh` (new), `infra/cluster/kind/{bootstrap.sh,kind-config.yaml}`, `infra/gitops/envs/staging/services/{gateway,identity}.yaml`, tests, READMEs. After the merge: `make -C infra/cluster cluster-up` once; `identity` and `edge` released in `dev` and promoted.

## Decisions

- **The default certificate of the controller, not `tls` in the chart.** The chart is pinned by each release, so a restore of an old release would take the certificate away again.
- **A script with openssl, not cert-manager.** One certificate does not need a controller.
- **The authority may sign `localtest.me` only** (a critical name constraint, which also refuses IP addresses). Whoever trusts it in a browser does not trust it for any other site.
- **The key of the authority stays in `~/.config/agora/tls`**, outside the cluster, and survives `cluster-delete`. The browser remembers for a year that these hosts need https, so a new authority would lock out a browser that trusted the old one.
- **`staging` keeps `ENV=staging`.** Only numbers and the seed change; the strict mode stays.

## Non-goals

- The gate itself (A11), more services in the cluster (A12 to A15).
- Trust in the browser or the keychain of the owner: by hand, in the README.

## Non-functional requirements

- A second `cluster-up` changes no certificate and does not restart the controller.

## Data classification

A generated password and two private keys. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Key of the authority | Somebody signs a certificate for another site | Readable by the owner only, never sent to the cluster, and the name constraint |
| Admin of `staging` | A known password | Generated in the Secret `identity-env`, different from the one of `dev`, in no file of Git |
| Gateway of `staging` | Higher limits allow a flood | A new cluster publishes 80 and 443 on 127.0.0.1 only. One created before this change still listens on every interface of the machine until it is created again |
