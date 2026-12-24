## RENAMED Requirements

- FROM: `### Requirement: Model server implements ai embedding contract`
- TO: `### Requirement: Model server implements the embedding contract`

## MODIFIED Requirements

### Requirement: Model server implements the embedding contract

The system SHALL provide an HTTP router endpoint on `:8100` that accepts `POST` requests with body `{"texts": ["text1", "text2"]}` (or OpenAI-compatible payload `{"input": ["..."]}`) and returns vectors formatted as `{"embeddings": [[...], [...]]}` (or OpenAI-shaped `{"data": [{"embedding": [...]}]}`). The output SHALL hold one vector for each text, in the order of the request, and every vector SHALL have the dimension of the model.

#### Scenario: Router serves embeddings conforming to ai parser

- **WHEN** a client sends `POST /embed` with `{"texts": ["apple", "banana"]}`
- **THEN** the router returns HTTP 200 with `{"embeddings": [[...], [...]]}` where each embedding has the expected dimension (e.g. 384 or 768)
- **VERIFIED BY**: `e2e/tests/e2e/features/modelserve/model_serving.feature` `Router serves embeddings conforming to ai parser`

#### Scenario: Router accepts OpenAI format embeddings request

- **WHEN** a client sends `POST /v1/embeddings` with `{"input": ["hello world"]}`
- **THEN** the router returns HTTP 200 with valid embedding vectors
- **VERIFIED BY**: `contexts/ai/modelserve/tests/test_contract_conformance.py` `test_v1_embeddings_conformance_openai_shape`

## REMOVED Requirements

### Requirement: GitOps deployment and network isolation

**Reason**: it admitted `ai`, which no longer calls the router.

**Migration**: the requirement "Only search and prometheus reach the router" replaces it.

## ADDED Requirements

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
