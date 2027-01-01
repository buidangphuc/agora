## Why

A web app holds the addresses of its environment, so the CI builds it once for `dev` and once for `staging`. `staging` is off, and the second build costs 5 to 6 minutes of every change that reaches the four web apps. The owner decided on 2027-01-01 to stop it.

## What Changes

- While `staging` is off, the CI builds the web apps for `dev` only.
- After the switch to on, the next run of the workflow `ci` builds what lacks an image for `staging`.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv/{ci,deploy,pipeline}.py`. To promote a web app after `staging` was off: switch it on, run the workflow `ci`, promote.

## Non-functional requirements

- Performance: one build per web app instead of two.

## Data classification

None.

## Threat model

- A promotion runs an image with the addresses of `dev`: it looks for the image under the name of `staging` only and is refused without one.
