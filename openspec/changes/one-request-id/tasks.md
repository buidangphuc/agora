## 1. Tests first

- [ ] 1.1 Red tests: session middleware, gateway interceptor, middleware of the three apps, outbound calls of `ai`

## 2. Implementation

- [ ] 2.1 Mint the id in the session package and pass it to the log line, the forwarded headers and the refresh call
- [ ] 2.2 Read the id in the gateway interceptor
- [ ] 2.3 Access log of `admin`
- [ ] 2.4 `ai`: `x-request-id` on the calls to `search` and `listing`

## 3. Verification

- [ ] 3.1 Vitest and pytest of the touched files, `tsc` and lint
