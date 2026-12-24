## 1. Completions (ai)

- [x] 1.1 List the names that must have no hit outside `plans`, `openspec/changes` and the ADRs of ai: 517 lines in 35 files before the change
- [x] 1.2 Red tests: the routes answer 404, the two stream settings do not exist, `make eval` grades the assistant and fails on one broken case
- [x] 1.3 Move the tests of the app shell to a test-only route
- [x] 1.4 Delete the module, its routes, factories, settings, telemetry, eval cases and tests
- [x] 1.5 Point `make eval` at the assistant cases with a pass rate of 100%
- [x] 1.6 FEATURES.yaml, README, usage, agent docs, observability and evals docs

## 2. RAG (ai, infra)

- [x] 2.1 Red tests: ai serves no listing search, has no setting and no import of a listing index, compose gives it none, `modelserve` does not admit it
- [x] 2.2 Delete the RAG module, the listing indexer and the `SearchService` servicer, with their settings, packages and tests
- [x] 2.3 Compose, e2e compose, units.yaml, the GitOps key list and the NetworkPolicy of `modelserve`
- [x] 2.4 FEATURES.yaml, READMEs, usage, agent docs, example environment files, context map and data architecture

## 3. Verification

- [x] 3.1 The names of 1.1 and of the RAG code have no hit outside `plans`, `openspec`, `metrics` and the ADRs, except in tests that assert they are gone and in the label "RAG" of the buyer page and of a comment in `ai.proto`, and in one docstring of `e2e/tests/e2e/support/ms_support.py`
- [x] 3.2 `openspec validate remove-ai-scaffolding --strict` and `spec_sync.py remove-ai-scaffolding --strict`
- [ ] 3.3 The assistant and recommendation e2e groups in an env without the RAG collection
- [ ] 3.4 In an e2e commit before the archive: rename the scenario `Router serves embeddings conforming to ai parser` in the spec delta, `modelserve/FEATURES.yaml` and `model_serving.feature` together, and drop the deleted file from the docstring of `ms_support.py`
- [ ] 3.5 At the archive: delete `openspec/specs/ai-listing-index`, and drop RAG from the purpose of `flag-trim` and ai from the purpose of `model-serving`
