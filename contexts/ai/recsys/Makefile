# recsys — offline PySpark ALS batch job.
# Spark/PySpark run in Docker/CI; the host targets (lint/compile/host-tests)
# need only python3. `run-local` needs PySpark + local Qdrant/Redis.

PY ?= uv run --no-sync python
IMAGE ?= localhost:5001/agora-recsys:local
SAMPLE ?= ./data/datasets/als_interactions/v4

.PHONY: help
help:
	@echo "install      - create .venv from uv.lock (Python 3.11, as the image)"
	@echo "compile      - byte-compile all sources (syntax gate, no PySpark needed)"
	@echo "lint         - ruff + black --check"
	@echo "fmt          - black + ruff --fix"
	@echo "test         - full pytest (Spark tests auto-skip without PySpark)"
	@echo "test-host    - the listed tests; the privacy, erasure store and dataset contract tests need Java and Docker"
	@echo "check-env    - .env.example drift gate"
	@echo "sample       - generate a tiny governed dataset (parquet + manifest) in the SAMPLE dir"
	@echo "run-local    - run the batch in local[*] (needs PySpark + Qdrant/Redis)"
	@echo "docker-build - build the Spark job image (context: monorepo root)"
	@echo "docker-run   - run the job container on agora_default"

.PHONY: install
install:
	uv sync --frozen --all-extras --python 3.11

.PHONY: compile
compile:
	$(PY) -m py_compile $$(find recsys sample_data tests -name '*.py')

.PHONY: lint
lint:
	$(PY) -m ruff check recsys tests sample_data
	$(PY) -m black --check recsys tests sample_data

.PHONY: fmt
fmt:
	$(PY) -m black recsys tests sample_data
	$(PY) -m ruff check --fix recsys tests sample_data

.PHONY: test
test:
	$(PY) -m pytest -q

.PHONY: test-host
test-host:
	$(PY) -m pytest -q tests/test_config.py tests/test_dataset.py tests/test_weights.py tests/test_recommend.py tests/test_env_drift.py tests/test_evals.py tests/test_drift.py tests/test_drift_generation.py tests/test_nearline.py tests/test_nearline_wire.py tests/test_nearline_consumer.py tests/test_ranker.py tests/test_point_id.py tests/test_structural_gate.py tests/test_generations.py tests/test_two_tower.py tests/test_two_tower_train.py tests/test_two_tower_features.py tests/test_two_tower_pipeline.py tests/test_two_tower_attributes.py tests/test_gbdt.py tests/test_ranker_contract.py tests/test_ranker_training.py tests/test_ranker_stage.py tests/test_nearline_consent.py tests/test_nearline_checkout.py tests/test_ranker_debias.py tests/test_registry_client.py tests/test_registry_aliases.py tests/test_registry_fail_closed.py tests/test_gate_als.py tests/test_gate_gbdt.py tests/test_gate_two_tower.py tests/test_two_tower_holdout.py tests/test_no_redis_registry.py tests/test_migrate_registry.py tests/test_candidate_attributes.py tests/test_registry_privacy.py tests/test_erasure.py tests/test_erasure_stores.py tests/test_erasure_compose.py tests/test_late_events.py tests/test_publish_erased.py tests/test_published_generation_golden.py tests/test_featurestore_dataset_contract.py tests/test_nearline_faults.py tests/test_consumers_real_broker.py

.PHONY: eval
eval:
	$(PY) -m recsys.evals

.PHONY: check-env
check-env:
	$(PY) -m pytest -q tests/test_env_drift.py

.PHONY: sample
sample:
	$(PY) sample_data/generate_sample.py $(SAMPLE)

.PHONY: run-local
run-local:
	DATASET_DIR=$(SAMPLE) $(PY) -m recsys

.PHONY: docker-build
docker-build:
	docker build -f contexts/ai/recsys/Dockerfile -t $(IMAGE) ../../..

.PHONY: docker-run
docker-run:
	docker run --rm --network agora_default \
		-e DATASET_DIR=/data/datasets/als_interactions/v4 \
		-e QDRANT_URL=http://qdrant:6333 \
		-e REDIS_HOST=redis -e REDIS_PORT=6379 \
		-v $(PWD)/data:/data \
		$(IMAGE)
