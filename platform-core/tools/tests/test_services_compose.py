import re
from pathlib import Path

COMPOSE = Path(__file__).resolve().parents[3] / "docker-compose.services.yaml"


def service(name):
    text = COMPOSE.read_text()
    return re.search(rf"(?ms)^  {re.escape(name)}:\n(.*?)(?=^  \S|^\S|\Z)", text).group(1)


def test_gateway_is_pointed_at_the_eval_service():
    addresses = re.findall(r"(?m)^\s+- UPSTREAM_EVAL_ADDR=(\S+)$", service("team-gateway"))
    assert addresses == ["team-eval:50067"]
    assert service("team-eval")
