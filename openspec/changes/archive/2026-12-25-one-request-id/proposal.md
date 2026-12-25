## Why

Every gateway call of a page has its own random id today, and the access log of the web apps has none. Nobody can go from a page to the log lines it
caused.

## What Changes

- The web middleware mints one id per request and never trusts the id of the browser.
- The access logs of `buyer` and `seller` gain `request_id`; `admin` gets an access log without the query.
- `ai` passes the id to `search` and `listing`.

## Capabilities

### Modified Capabilities
- `observability`

## Impact

`packages/web/{session,gateway-server}`, the three web apps, `contexts/ai/ai`. No contract, event, database or settings change.

## Non-goals

- No tracing in the browser and no id returned to the browser.
- The response ids of search, assistant and recommendations stay separate; impressions join on them.

## Non-functional requirements

- One UUID per request; no new request and no new dependency.

## Data classification

The id is random and holds no personal data. The admin log holds no query, because an operator may search by phone number or e-mail.

## Threat model

- A browser cannot plant an id in the logs through the web apps. `gateway` still checks the shape of the id of a direct caller.
