## 1. Code track (ai)

- [x] 1.1 Red tests: latency, cost, the shared metadata sample, the mask through the real SDK, the flush at shutdown
- [x] 1.2 `latency_ms` and `token_cost`, the two price settings
- [x] 1.3 One mask on the client, the propagated attributes and the error text; `RedactionPolicy.from_trace_content` deleted
- [x] 1.4 The flush at shutdown after the deferred exports

## 2. Code track (eval, observability)

- [x] 2.1 Red tests: figures as text, NULL for an arm without figures, no row in the panel queries
- [x] 2.2 The client reads numeric text; migration 0002; the panel queries

## 3. Code track (langfuse-setup, modelserve)

- [x] 3.1 Red tests: BOOLEAN and `stringValue` scores; latency for 200, 502 and 503
- [x] 3.2 The verdict reader and the latency observation

## 4. E2E track (e2e)

- [x] 4.1 No new e2e scenario: each scenario is proven by a lower test; FEATURES.yaml entries of the owning units

## 5. Specs and docs

- [x] 5.1 Deltas, READMEs, ADR-0012
- [x] 5.2 `openspec validate --strict` and `spec_sync.py --strict`

## 6. Verification with the langfuse profile

- [ ] 6.1 Record one live CATEGORICAL v3 score row into `contexts/ai/langfuse-setup/tests/fixtures/score_rows_v3.json`
- [ ] 6.2 Ask the assistant a question with a phone number, let eval poll: latency above 0, no cost, a masked question in Langfuse
