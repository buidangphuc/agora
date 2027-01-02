## Why

The admin menu is one horizontal strip of links without a current-page mark or visible group names, each page builds its own title, and the overview mixes English engineering words and links to localhost tools with the figures staff need.

initiative: ui-system (round R2, ADMIN-SHELL)

## What Changes

- The menu is the shared side navigation with named groups, a current-page mark and a folded state.
- Every page draws its title with the shared page header.
- The overview is in Vietnamese; engineer figures and tools stand under their own heading, and a tool is linked only when its address is configured.
- The reports are drawn with the shared controls and their forms keep the choices of each other.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-area-navigation`: the shape of the menu and the page titles.
- `admin-insights-panels`: the overview around the reports.

## Impact

`apps/admin`, the admin service of `infra/compose/services.yaml` (three optional addresses), one e2e page object. No service, no contract.

## Non-goals

- Filters, paging, states and tables of the lists (ADMIN-LISTS).
- Confirmations and forms (ADMIN-DECISIONS).

## Non-functional requirements

- Every control of the menu is at least 44 px high.
- The current page and the folded state are carried by ARIA states.
- The server draws the folded menu from its cookie.
- No new dependency.

## Data classification

No personal data. The cookie of the menu holds one flag.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Admin pages | Elevation of privilege: the menu is read as access control | The menu is drawn from the scopes; the middleware, the pages and the gateway decide as before |
| Tool addresses | Tampering: a configured address with another scheme runs script | Only `http` and `https` addresses are linked |
| Tool addresses | Information disclosure: internal addresses shown | Read on the server, drawn only for `insight.view`, unset by default |
| The menu cookie | Tampering: any value is sent back | Only `1` folds |

## Rollout and rollback

Released with the admin app. An environment that wants the tool links sets the three addresses. A fault is fixed forward.
