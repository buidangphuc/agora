# model-serving Specification

## Purpose
Defines modelserve, the internal ML serving router: the embedding contract that `search` calls, the Redis embedding cache keyed by model version and input, pass-through proxying for reranking and generation, queue-depth backpressure, and its GitOps deployment and network isolation.

## Requirements

### Requirement: Model server implements the embedding contract

The system SHALL provide an HTTP router endpoint on `:8100` that accepts `POST` requests with body `{"texts": ["text1", "text2"]}` (or OpenAI-compatible payload `{"input": ["..."]}`) and returns vectors formatted as `{"embeddings": [[...], [...]]}` (or OpenAI-shaped `{"data": [{"embedding": [...]}]}`). The output SHALL hold one vector for each text, in the order of the request, and every vector SHALL have the dimension of the model.

#### Scenario: Router serves embeddings conforming to ai parser

- **WHEN** a client sends `POST /embed` with `{"texts": ["apple", "banana"]}`
- **THEN** the router returns HTTP 200 with `{"embeddings": [[...], [...]]}` where each embedding has the expected dimension (e.g. 384 or 768)
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_embed_golden.py` `test_the_router_answer_equals_the_golden_that_search_reads`; `contexts/catalog/search/internal/retrieval/embed_client_test.go` `TestHTTPEmbedClient_ReadsTheRecordedModelserveAnswer`; `contexts/ai/modelserve/tests/test_contract_conformance.py` `test_embed_conformance_ai`

#### Scenario: Router accepts OpenAI format embeddings request

- **WHEN** a client sends `POST /v1/embeddings` with `{"input": ["hello world"]}`
- **THEN** the router returns HTTP 200 with valid embedding vectors
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_contract_conformance.py` `test_v1_embeddings_conformance_openai_shape`

### Requirement: Redis vector caching by model version and input hash

The model server router SHALL check Redis for cached vectors keyed by `hash(model_version + text)` before forwarding embedding requests to upstream inference runtimes. Cached vectors SHALL be returned immediately without calling the backend. Cache misses SHALL be batched, forwarded to the upstream TEI embed runtime, and stored in Redis with a configurable TTL.

#### Scenario: Embedding cache hit skips upstream inference

- **WHEN** an embedding request is made for a text whose vector is already cached in Redis under the active `model_version`
- **THEN** the router returns the cached vector immediately without contacting the TEI backend
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_cache_hit_does_not_call_the_upstream_again`

#### Scenario: Multi-text embedding splits cache hits and misses

- **WHEN** an embedding request contains a mix of cached and uncached texts
- **THEN** the router fetches cached vectors from Redis, forwards only the uncached subset to TEI, populates Redis with newly computed vectors, and returns all vectors in the original request order
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_only_cache_misses_go_upstream_and_vectors_keep_request_order`

### Requirement: Upstream proxying for reranking and text generation

The model server router SHALL proxy rerank requests (`POST /rerank`) to Hugging Face TEI reranker (`:8102`) and text generation / chat completions (`POST /v1/chat/completions` or `POST /generate`) to vLLM (`:8103`).

#### Scenario: Router proxies rerank requests

- **WHEN** a client posts `{"query": "shoes", "texts": ["red sneakers", "blue jacket"]}` to `POST /rerank`
- **THEN** the router forwards the payload to the TEI rerank upstream and returns the ranked results
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_rerank_is_proxied_unchanged_in_both_directions`

#### Scenario: Router proxies chat completions to vLLM

- **WHEN** a client posts an OpenAI-compatible chat completion payload to `POST /v1/chat/completions`
- **THEN** the router proxies the request to vLLM and returns the completion response
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_chat_completion_is_proxied_unchanged_in_both_directions`

### Requirement: Admission control and queue depth backpressure

The model server router SHALL track pending in-flight requests and enforce a maximum queue depth threshold (`MAX_QUEUE_DEPTH`). When in-flight requests exceed this limit, the router SHALL return `429 Too Many Requests` with a `Retry-After` header.

#### Scenario: Backpressure on queue depth saturation

- **WHEN** the number of concurrent in-flight requests exceeds `MAX_QUEUE_DEPTH`
- **THEN** incoming requests receive HTTP status 429 with a `Retry-After` header to shed load and trigger downstream failover / retry
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_router.py` `test_requests_beyond_the_queue_depth_get_429_and_admitted_ones_finish`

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

### Requirement: Only search and prometheus reach the router

The platform model serving capability SHALL be deployable via GitOps manifests in `gitops` with separate Deployments per role (router, embed, rerank, vLLM), explicit resource limits / node affinities, and a Kubernetes NetworkPolicy ensuring only `search` and its indexer (embedding at query and index time, reranking) and prometheus can access the router port `:8100`.

#### Scenario: NetworkPolicy admits only search and prometheus

- **WHEN** network traffic targets port `:8100` of `modelserve` in Kubernetes
- **THEN** only pods labeled `app: search` or `app: search-indexer` (or internal prometheus scrapers) are permitted ingress
- **VERIFIED BY**: `infra/gitops/tests/test_modelserve_manifests.py` `test_network_policy_admits_only_its_clients_and_prometheus`

#### Scenario: A pod that is not a client is not admitted

- **WHEN** a pod labeled `app: ai` opens a connection to port `:8100` of `modelserve` in Kubernetes
- **THEN** no ingress rule of the NetworkPolicy admits it
- **VERIFIED BY**: `infra/gitops/tests/test_modelserve_manifests.py` `test_network_policy_admits_only_its_clients_and_prometheus`
