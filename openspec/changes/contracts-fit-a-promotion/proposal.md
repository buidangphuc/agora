initiative: context-deploy

## Why

A context that moves to an environment alone can meet a caller or a provider there that was built with other contracts. Nothing says so today. This is the first
half of package A4b of `plans/context-deploy/plan.md` in its small form.

## What Changes

- New module `tools/devenv/compat.py`. For contexts that move to a commit it looks at every direct call to or from a context that runs in the environment, and
  refuses the pair when the contracts of the provider differ between the two commits. It names the context to add.
- The change `staging-gets-what-ran-in-dev` calls the module from `deploy.py` and adds the message for a migration that fails.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv/compat.py` and its tests. `units.yaml` gets no new field: a unit serves the package with its own id, and the module lists the three exceptions
(`ai` also serves `chat` and `recommendation`, `referral` also serves `sharing`). A test compares this with the services that the code registers.

## Non-goals

- `buf breaking`, a search in the code of the caller, sets that are completed automatically, and events between contexts.
- A judgement whether a difference breaks something. A rule that is written only in a comment of a `.proto` file is not seen (owner, 2026-12-25: comments do not count).
- The packages that a contract imports, except `common`: `order.proto` uses messages of `identity` and `payment`, and a change there is not seen for callers of `order`.
- Calls without a contract package: the web apps to the gateway, `search` to `modelserve`, the public keys of `identity`.

## Non-functional requirements

- The check reads only Git and `units.yaml`. It needs no cluster, no network and no build.

## Data classification

No data beyond source code and commit ids.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| The environment | A commit that is not in the checkout is taken as equal | A commit without contracts in the checkout is an error |
| The environment | A new contract package has no known provider and is never compared | A test compares the packages with the services that the code registers |
