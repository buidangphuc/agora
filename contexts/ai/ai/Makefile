.PHONY: help dev proto test eval lint format typecheck check ci hooks-install \
        smoke-langfuse smoke-langfuse-prompt \
        docker-build docker-run

UV_CACHE_DIR ?= .uv-cache
UV := PYTHONDONTWRITEBYTECODE=1 UV_CACHE_DIR=$(UV_CACHE_DIR) uv
# Dev/test run with every optional extra installed ([ai], [aws], [mongo], ...).
# Production installs pick extras explicitly: `uv sync --extra ai` etc.
UV_RUN := $(UV) run --all-extras

help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: proto ## Run dev server with autoreload
	$(UV_RUN) uvicorn main:app --reload --host 0.0.0.0 --port 8000

proto: ## Generate gRPC stubs from the contract (contracts -> app/transport/grpc/_pb)
	$(UV_RUN) python -m scripts.gen_proto

test: proto ## Run pytest
	$(UV_RUN) pytest -v

eval: ## Run the eval gate (assistant grounding and L1 cases; every case must pass)
	$(UV_RUN) python -m scripts.run_eval --cases evals/assistant_grounding.jsonl --min-score 1
	$(UV_RUN) python -m scripts.run_eval --cases evals/assistant_l1.jsonl --min-score 1

test-fast: proto ## Run pytest in parallel via pytest-xdist
	$(UV_RUN) pytest -n auto

lint: ## Ruff lint
	$(UV_RUN) ruff check .

format: ## Ruff format
	$(UV_RUN) ruff format .

check: ## Ruff lint + format check (no auto-fix)
	$(UV_RUN) ruff check .
	$(UV_RUN) ruff format --check .

check-env: ## Verify .env.example matches Settings fields
	$(UV_RUN) python -m scripts.check_env_example

typecheck: proto ## Pyright type check
	$(UV_RUN) pyright

ci: proto check check-env typecheck test ## Full CI suite locally

hooks-install: ## Install pre-commit hooks
	$(UV) run pre-commit install --install-hooks

smoke-langfuse: ## Run Langfuse callback smoke
	$(UV_RUN) python -m scripts.smoke.langfuse_callback

smoke-langfuse-prompt: ## Run Langfuse prompt smoke
	$(UV_RUN) python -m scripts.smoke.langfuse_prompt

docker-build: ## Build docker image
	docker build --build-context contract=../../../contracts -t ai-platform-template:local .

docker-run: ## Run local docker compose stack
	docker compose --project-directory . -f ops/compose/local.yaml up
