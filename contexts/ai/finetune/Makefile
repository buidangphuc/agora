.PHONY: help install test test-one run hooks-install

help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

install: ## Editable install with dev + cpu extras
	uv sync --frozen --extra dev --extra cpu

test: ## Run the offline test suite (no GPU/dataset needed)
	uv run --no-sync pytest tests/ -q

test-one: ## Run tests matching an expression: make test-one k=stages
	uv run --no-sync pytest tests/ -q -k "$(k)"

run: ## Run the full pipeline (downloads the sample dataset on first run)
	uv run --no-sync datascience run

hooks-install: ## Install the pre-commit hooks (detect-secrets)
	uv run --no-sync pre-commit install
