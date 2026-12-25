# recs-on-cluster Specification

## Purpose
Defines what the cluster runs so it can serve recommendations: Qdrant, ai's recommendation backends and stores, the nearline consumer, the network policies between them, and publishing the featurestore and recsys images.

## Requirements

### Requirement: The cluster runs Qdrant for recommendations

The GitOps repo SHALL define Qdrant as a StatefulSet in `platform/infra` with a persistent volume claim template mounted at
`/qdrant/storage`, a ClusterIP Service named `qdrant` exposing 6333 and 6334, resource requests and limits, a non-root
security context with a read-only root filesystem, and an image tag equal to the one docker compose pins. A
NetworkPolicy SHALL allow ingress to it only from `ai` and `recsys`.

#### Scenario: Qdrant is pinned to the compose version

- **WHEN** the Qdrant manifest and the compose infra file are read
- **THEN** the Qdrant StatefulSet image tag equals the compose `qdrant` image tag and is not `latest`
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_qdrant_image_tag_equals_compose`

#### Scenario: Qdrant is persistent and hardened

- **WHEN** the Qdrant manifest is rendered
- **THEN** it has a volume claim template mounted at `/qdrant/storage`, resource requests and limits, and a non-root,
  read-only-root-filesystem security context with all capabilities dropped, and a Service `qdrant` exposes 6333 and 6334
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_qdrant_is_persistent_and_hardened`

#### Scenario: Qdrant accepts only its recommendation clients

- **WHEN** the Qdrant NetworkPolicy is rendered
- **THEN** its only ingress sources are `app: ai` and `app: recsys`
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_qdrant_admits_only_its_recommendation_clients`

### Requirement: ai serves recommendations from the cluster stores

ai's cluster values SHALL point at the in-cluster Qdrant and valkey
Services: the collection and cache contract the recsys job writes, featurestore online features on Redis DB 2, and nearline
signals on Redis DB 0. ai's ingress allow-list SHALL stay `gateway`, `search-indexer`, `listing` and `prometheus`.

#### Scenario: ai points at the cluster stores

- **WHEN** `infra/gitops/chart` is rendered for ai with its service values
- **THEN** the container env has `RECS_QDRANT_URL` naming Service `qdrant`
  and `RECS_QDRANT_COLLECTION` equal to the recsys item collection, `RECS_FEATURESTORE_REDIS_URL` on `valkey` DB 2,
  `RECS_NEARLINE_REDIS_URL` on `valkey` DB 0, and the cache prefix, schema and Redis host match the recsys job config
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_ai_env_points_at_the_cluster_stores_the_jobs_write`

#### Scenario: ai keeps its ingress allow-list

- **WHEN** `infra/gitops/chart` is rendered for ai with its service values
- **THEN** its NetworkPolicy ingress sources are exactly `gateway`, `search-indexer`, `listing` and `prometheus`
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_ai_renders_exactly_its_ingress_allow_list`

### Requirement: A nearline consumer keeps CTR signals fresh in the cluster

The GitOps repo SHALL define a `recsys-nearline` Deployment with one replica running the recsys image
with entrypoint `python -m recsys.nearline`, consuming `analytics.events` from the `redpanda` Service and writing to the `valkey`
Service on DB 0, with resource requests and limits, a non-root security context, and no secret values.

#### Scenario: The nearline consumer is wired to the cluster brokers

- **WHEN** the nearline manifest is rendered
- **THEN** the Deployment has one replica, runs `python -m recsys.nearline` from the `recsys` image, and its env
  names the `redpanda` broker, topic `analytics.events` and Redis host `valkey`, which exist as Services in the cluster
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_nearline_consumer_is_wired_to_the_cluster_brokers`

### Requirement: Recommendation pods reach only the stores they need

The recsys CronJob pods and the nearline pods SHALL each have a NetworkPolicy with no ingress and egress limited to DNS and
their stores: recsys to `qdrant`, `valkey` and `mlflow` (TCP 5050), nearline to `redpanda` and `valkey`.

_Migration note (recsys-auto-train): the recsys egress gains the model registry (MLflow, cluster-internal); nothing else changes._

#### Scenario: The recsys job and nearline egress is limited to their stores

- **WHEN** the recsys and nearline NetworkPolicies are rendered
- **THEN** each allows no ingress, and its egress targets are DNS plus exactly the store pods and ports named above
- **VERIFIED BY**: `infra/gitops/tests/test_recs_manifests.py` `test_recsys_and_nearline_reach_only_dns_and_their_stores`

### Requirement: The recommendation workloads are kept but not deployed

The manifests of `recsys` and nearline SHALL stay in `infra/gitops/platform/recsys`, and no environment deploys them. Qdrant SHALL stay in `infra/gitops/platform/infra`, where a preview
can ask for it.

#### Scenario: Nothing deploys recsys, and a preview can ask for Qdrant

- **WHEN** the stores a preview can ask for and the paths of the ApplicationSets are read
- **THEN** Qdrant is one of the stores, and the check fails when a folder of machine learning is one too
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_nothing_deploys_the_ml_data_and_monitoring_folders`
