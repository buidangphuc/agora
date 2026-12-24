## 1. Completions (ai)

- [x] 1.1 List the names that must have no hit outside `plans`, `openspec/changes` and the ADRs of ai: 517 lines in 35 files before the change
- [x] 1.2 Red tests: the routes answer 404, the two stream settings do not exist, `make eval` grades the assistant and fails on one broken case
- [x] 1.3 Move the tests of the app shell to a test-only route
- [x] 1.4 Delete the module, its routes, factories, settings, telemetry, eval cases and tests
- [x] 1.5 Point `make eval` at the assistant cases with a pass rate of 100%
- [x] 1.6 FEATURES.yaml, README, usage, agent docs, observability and evals docs

## 2. RAG (ai)

- [ ] 2.1 Delete the RAG module, the listing indexer and the `SearchService` servicer of ai, with their settings, deployment entries, tests and scenarios

## 3. Verification

- [ ] 3.1 The names of 1.1 have no hit
- [ ] 3.2 `openspec validate remove-ai-scaffolding --strict` and `spec_sync.py remove-ai-scaffolding --strict`
- [ ] 3.3 The assistant and recommendation e2e groups in an env without the RAG collection
