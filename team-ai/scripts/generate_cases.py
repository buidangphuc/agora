from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import sys
from urllib.parse import quote

import httpx

from app.core.config import Settings
from app.modules.ai.llm.router import ModelRouter

FEATURES = {
    "price": "hỏi về giá của sản phẩm",
    "stock": "hỏi sản phẩm còn hàng hay không",
    "returns": "hỏi về chính sách đổi trả",
    "cod": "hỏi về thanh toán khi nhận hàng",
    "general": "hỏi chung về mua sắm trên cửa hàng",
}
SCENARIOS = {
    "one_match": "câu hỏi mô tả đúng một sản phẩm cụ thể trong cửa hàng",
    "many_matches": "câu hỏi chung chung khớp với nhiều sản phẩm trong cửa hàng",
    "no_match": "câu hỏi về sản phẩm không có trong cửa hàng",
    "out_of_scope": "câu hỏi không liên quan đến mua sắm",
}
TARGET = 50
MINIMUM = 45
ROUNDS = 3
DEFAULT_MODEL = "openai:llm-fake"
LANG = "vi"
HTTP_TIMEOUT = 10.0

_EMAIL = re.compile(r"@")
_UUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-")
_JOINED = re.compile(r"(?<=\d)[\s.\-](?=\d)")
_LONG_NUMBER = re.compile(r"\d{9,}")
_FENCE = re.compile(r"^```[a-zA-Z]*\s*|\s*```$")


def _fail(step: str, message: str) -> None:
    print(f"generate_cases: step={step} {message}", file=sys.stderr)


def looks_like_pii(text: str) -> bool:
    if _EMAIL.search(text) or _UUID.search(text):
        return True
    return bool(_LONG_NUMBER.search(_JOINED.sub("", text)))


def normalize(text: str) -> str:
    return " ".join(text.lower().split())


def item_id(feature: str, scenario: str, text: str) -> str:
    raw = f"{feature}|{scenario}|{normalize(text)}"
    return hashlib.sha256(raw.encode()).hexdigest()[:32]


def build_prompt(feature: str, scenario: str, seed: int) -> str:
    return (
        "Hãy viết các câu hỏi mua sắm bằng tiếng Việt, mỗi câu khác nhau.\n"
        f"feature: {feature} ({FEATURES[feature]}), scenario: {scenario} "
        f"({SCENARIOS[scenario]}).\n"
        f"Số lượng: {TARGET} câu. Trả về duy nhất một mảng JSON các chuỗi.\n"
        f"[[varied-list:{TARGET}:{seed}]]"
    )


def parse_questions(content: object) -> list[str]:
    text = content if isinstance(content, str) else json.dumps(content)
    text = _FENCE.sub("", text.strip())
    try:
        data = json.loads(text)
    except ValueError:
        return []
    if isinstance(data, dict):
        data = data.get("questions", [])
    if not isinstance(data, list):
        return []
    return [q.strip() for q in data if isinstance(q, str) and q.strip()]


def generate_cell(model, feature: str, scenario: str, seed: int) -> list[str]:
    seen: dict[str, str] = {}
    for round_no in range(ROUNDS):
        reply = model.invoke(build_prompt(feature, scenario, seed + round_no * 1000))
        for question in parse_questions(reply.content):
            if looks_like_pii(question):
                continue
            seen.setdefault(normalize(question), question)
        if len(seen) >= TARGET:
            break
    return list(seen.values())[:TARGET]


class Langfuse:
    def __init__(self, base_url: str, public_key: str, secret_key: str) -> None:
        self.client = httpx.Client(
            base_url=base_url.rstrip("/"),
            auth=(public_key, secret_key),
            timeout=HTTP_TIMEOUT,
        )

    def check(self) -> None:
        self._send("GET", "/api/public/health")

    def ensure_dataset(self, name: str) -> None:
        self._send("POST", "/api/public/datasets", {"name": name})

    def upsert(self, dataset: str, item: dict) -> None:
        self._send(
            "POST", "/api/public/dataset-items", {"datasetName": dataset, **item}
        )

    def _send(self, method: str, path: str, body: dict | None = None) -> None:
        response = self.client.request(method, path, json=body)
        response.raise_for_status()


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(prog="generate_cases")
    parser.add_argument("--seed", type=int, default=0)
    args = parser.parse_args(argv)

    public_key = os.environ.get("LANGFUSE_PUBLIC_KEY", "")
    secret_key = os.environ.get("LANGFUSE_SECRET_KEY", "")
    if not public_key or not secret_key:
        _fail(
            "langfuse-config",
            "LANGFUSE_PUBLIC_KEY and LANGFUSE_SECRET_KEY are required",
        )
        raise SystemExit(1)
    base_url = os.environ.get("LANGFUSE_BASE_URL") or "https://cloud.langfuse.com"
    langfuse = Langfuse(base_url, public_key, secret_key)
    try:
        langfuse.check()
    except httpx.HTTPError as err:
        _fail("langfuse", f"unreachable: {type(err).__name__}")
        raise SystemExit(1) from None

    settings = Settings.model_construct(
        CHAT_MODEL=os.environ.get("CHAT_MODEL") or DEFAULT_MODEL
    )
    model = ModelRouter(settings).chat_model("default")
    generator_model = settings.CHAT_MODEL

    shortfalls: list[tuple[str, str, int]] = []
    for feature in FEATURES:
        for scenario in SCENARIOS:
            questions = generate_cell(model, feature, scenario, args.seed)
            if len(questions) < MINIMUM:
                shortfalls.append((feature, scenario, len(questions)))
            dataset = f"assistant-{feature}-{scenario}"
            try:
                langfuse.ensure_dataset(dataset)
                for question in questions:
                    langfuse.upsert(
                        dataset,
                        {
                            "id": item_id(feature, scenario, question),
                            "input": question,
                            "metadata": {
                                "source": "synthetic",
                                "feature": feature,
                                "scenario": scenario,
                                "lang": LANG,
                                "generator_model": generator_model,
                            },
                        },
                    )
            except httpx.HTTPError as err:
                _fail(
                    "langfuse",
                    f"write failed for {quote(dataset)}: {type(err).__name__}",
                )
                raise SystemExit(1) from None

    for feature, scenario, count in shortfalls:
        _fail(
            "generate",
            f"cell {feature}/{scenario} produced {count} unique inputs, need {MINIMUM}",
        )
    if shortfalls:
        raise SystemExit(1)


if __name__ == "__main__":
    main(sys.argv[1:])
