## ADDED Requirements

### Requirement: Search uses the model server on the plain local stack

`infra/compose/services.yaml` SHALL give `search` and `search-indexer` the address of `modelserve` and SHALL start both after it is healthy, so a
listing created on the plain stack gets an embedding. `e2e/compose/standing.yaml` SHALL NOT repeat either setting.

#### Scenario: The plain stack gives search the model server
- **WHEN** the compose file is read
- **THEN** `search` and `search-indexer` have `MODEL_SERVER_URL=http://modelserve:8100` and wait for `modelserve` to be healthy, and `standing.yaml` repeats neither
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_search_uses_the_model_server_of_the_plain_stack`
