import os
import subprocess
import sys
from pathlib import Path

import pytest

from tests.factories import api_key_entry

ROOT = Path(__file__).resolve().parents[2]


@pytest.mark.parametrize("environment", ["production", "prod"])
def test_the_process_refuses_to_start_with_docs_on_in_production(tmp_path, environment):
    env = {
        "PATH": os.environ["PATH"],
        "PYTHONPATH": str(ROOT),
        "ENVIRONMENT": environment,
        "DOCS_ENABLED": "true",
        "AUTH_API_KEYS": api_key_entry("svc", "long-enough-token-1", "admin"),
        "CORS_ALLOW_ORIGINS": "https://app.example.com",
        "TRUSTED_HOSTS": "api.example.com",
        "REDIS_HOST": "127.0.0.1",
        "SERVER_HOST": "127.0.0.1",
        "SERVER_PORT": "0",
    }
    result = subprocess.run(
        [sys.executable, "-m", "app.serve"],
        cwd=tmp_path,
        env=env,
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )

    assert result.returncode != 0
    output = result.stdout + result.stderr
    assert "DOCS_ENABLED must be false in production" in output
    assert "long-enough-token-1" not in output
