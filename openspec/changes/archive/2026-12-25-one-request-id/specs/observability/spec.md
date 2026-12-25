## ADDED Requirements

### Requirement: One request id names every call of one web request

The middleware of `buyer`, `seller` and `admin` SHALL mint one request id per request and SHALL replace any `x-request-id` the browser sent. The access
log line, the headers the page reads and the call that refreshes the session SHALL hold that id. Every gateway call of the request SHALL carry it as
`x-request-id`; an explicit id of the caller SHALL win, and a call outside a request SHALL carry a random id. The access log of `admin` SHALL hold the
path without the query.

#### Scenario: A browser cannot choose the request id
- **WHEN** a browser sends two requests with `x-request-id: chosen-by-browser`
- **THEN** each request is forwarded to the page with its own new id, and neither is `chosen-by-browser`
- **VERIFIED BY**: `packages/web/session/src/middleware.test.ts` `replaces a request id of the browser with a new one per request`

#### Scenario: The log line, the page and the refresh call hold the same id
- **WHEN** a request with an expired session passes the middleware of an app
- **THEN** its access log line ends with `request_id=<id>`, and the same id is in the forwarded header and in the refresh call
- **VERIFIED BY**: `apps/buyer/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`, `apps/seller/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`, `apps/admin/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`

#### Scenario: Two gateway calls of one page carry the same id
- **WHEN** a page makes two gateway calls while it serves a request with the id `req-page-1`
- **THEN** both calls carry `x-request-id: req-page-1`, and a call outside a request carries a random id
- **VERIFIED BY**: `packages/web/gateway-server/src/auth.test.ts` `two calls of one page carry the request id of the page`

#### Scenario: The admin access log holds no query
- **WHEN** an operator opens `/admin/users?q=0901234567`
- **THEN** the access log line holds `/admin/users` and not the query
- **VERIFIED BY**: `apps/admin/src/middleware.test.ts` `the access log holds the path without the query`

### Requirement: ai passes the request id to the services it calls

`ai` SHALL send the request id of the call it serves as `x-request-id` on its calls to `search` and `listing`.

#### Scenario: The assistant's search and listing calls carry the incoming id
- **WHEN** `ai` serves a call with the request id `req-42` and reads from `search` and `listing`
- **THEN** both calls carry `x-request-id: req-42`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_adapters.py` `test_outbound_calls_carry_the_request_id_of_the_served_call`
