## ADDED Requirements

### Requirement: Request latency is observed for every proxied endpoint

The model server router SHALL observe `modelserve_request_duration_seconds{endpoint,status_code}` once for each admitted rerank
and generation request, for success and for error, and for each successful embedding request.

#### Scenario: Rerank and generate latency is observed
- **WHEN** a request to `/rerank`, `/generate` or `/v1/chat/completions` is answered with 200, 502 or 503
- **THEN** `modelserve_request_duration_seconds` SHALL gain one observation with the endpoint and that status code
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_rerank_and_generate_latency_is_observed`

#### Scenario: An unexpected error is observed as 500
- **WHEN** the upstream answers `/rerank` with a body that is not JSON
- **THEN** one observation with status code 500 SHALL be recorded
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_an_unexpected_error_is_observed_as_500`
