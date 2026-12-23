.PHONY: install test lint format

install:
	uv sync --frozen --all-extras

test:
	uv run --no-sync pytest -v tests/

lint:
	uv run --no-sync ruff check .

format:
	uv run --no-sync ruff format .
