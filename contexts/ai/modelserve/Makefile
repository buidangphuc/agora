.PHONY: install test lint run clean

install:
	uv sync --frozen --all-extras

test:
	uv run --no-sync pytest -v tests/

lint:
	uv run --no-sync ruff check .

format:
	uv run --no-sync ruff format .

run:
	uv run --no-sync python -m modelserve

clean:
	rm -rf build dist *.egg-info .pytest_cache .ruff_cache
