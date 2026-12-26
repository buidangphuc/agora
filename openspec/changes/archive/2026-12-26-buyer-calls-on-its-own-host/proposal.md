initiative: context-deploy

## Why

In an environment the buyer app and the gateway have hosts of their own. The browser sends the cookies of the buyer app only to its own host, so the gateway sees every tracking beacon of a signed-in buyer as anonymous and without consent, and it refuses the live stream of a conversation with 401:
a new message shows after a poll of 4 seconds. On compose both are `localhost`, where cookies ignore the port, so nobody saw it there. Three e2e scenarios are left out of `staging` for this reason.

## What Changes

- The ingress of `buyer` leads `/api/track` and `/api/events/live` to `gateway`.
- The buyer app is built with its own host as the address for these calls.
- The three scenarios run in `staging` again.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`infra/gitops/chart/templates/ingress.yaml` (new value `ingress.routes`), `infra/gitops/services/buyer.yaml`, `infra/gitops/envs/*/services/buyer.yaml`, `e2e/not-on-the-cluster.yaml`. A new image and a release of `buyer`. No code of an app or a service changes.

## Decisions

- **The call goes to the cookie, not the cookie to the call.** Cookies for all of `<env>.localtest.me` would send the session of a buyer to the seller app, the admin app and the storage host too.
- **Two exact paths, not all of `/api`.** The buyer app has routes of its own under `/api`, and the RPCs of the browser go through its server.
- **The api host keeps both routes** for clients without a browser and for the previews.

## Non-goals

- Beacons of the seller app: its session cookie has another name, which the gateway does not read, so they stay anonymous on every host.
- Previews: their buyer app still calls the api host.

## Non-functional requirements

- The live stream is not buffered by the ingress: a message shows within 10 seconds, as the scenario asks.

## Data classification

No new data. Beacons of signed-in buyers carry their account id in the event, as specified and as on compose.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Session of a buyer | It reaches another app | It stays a cookie of the buyer host |
| Gateway | More of it is reachable on the buyer host | Two exact paths, which are public on the api host already |
