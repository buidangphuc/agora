## 1. Tests first

- [ ] 1.1 Red tests: spans of `gateway`, spans of `ai`, compose

## 2. Implementation

- [ ] 2.1 `gateway`: server span for procedures and routes, none for the live event stream
- [ ] 2.2 `ai`: server span per RPC, loaded only with an endpoint
- [ ] 2.3 Compose: `otel` extra and endpoint of `ai`

## 3. Verification

- [ ] 3.1 Go tests of `internal/edge`, pytest of the transport tests, lint
- [ ] 3.2 The stack starts with and without the observability profile, and one Jaeger trace shows `gateway` and `ai`
