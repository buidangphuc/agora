import os
from dataclasses import dataclass
from pathlib import Path

from langfuse_setup.errors import StepError

ROOT = Path(__file__).resolve().parent.parent


@dataclass(frozen=True)
class Settings:
    base_url: str
    public_key: str
    secret_key: str
    gateway_url: str
    llm_base_url: str


def load_settings(need_gateway: bool = False) -> Settings:
    missing = [
        name
        for name in ("LANGFUSE_BASE_URL", "LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY")
        if not os.environ.get(name)
    ]
    if need_gateway and not os.environ.get("GATEWAY_URL"):
        missing.append("GATEWAY_URL")
    if missing:
        raise StepError("config", "missing environment variable(s): " + ", ".join(missing))
    return Settings(
        base_url=os.environ["LANGFUSE_BASE_URL"].rstrip("/"),
        public_key=os.environ["LANGFUSE_PUBLIC_KEY"],
        secret_key=os.environ["LANGFUSE_SECRET_KEY"],
        gateway_url=os.environ.get("GATEWAY_URL", "").rstrip("/"),
        llm_base_url=os.environ.get("LLM_FAKE_BASE_URL", "http://llm-fake:8099/v1"),
    )
