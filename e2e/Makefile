VENV ?= $(shell which .venv/bin/pytest >/dev/null 2>&1 && echo ".venv/bin/" || echo "")

.PHONY: install lint format features-check spec-check clean

install:            ## Install deps + Playwright Chromium
	uv sync --frozen --all-extras
	uv run --no-sync playwright install chromium

lint:
	$(VENV)ruff check .
	$(VENV)black --check .

format:
	$(VENV)black .

features-check:     ## Fail on any manifest or coverage error (the CI runs it)
	$(VENV)python scripts/features.py --strict

spec-check:         ## Scenarios of an OpenSpec change have their proof (the CI runs it): make spec-check CHANGE=<id>
	$(VENV)python scripts/features.py --strict
	$(VENV)python scripts/spec_sync.py $(CHANGE) --strict

clean:
	rm -rf test-results .pytest_cache .ruff_cache
