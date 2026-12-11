import hashlib
import json
from pathlib import Path
from typing import Any

from langfuse_setup.errors import StepError
from langfuse_setup.settings import ROOT, Settings

CONNECTION_NAME = "llm-fake"
JUDGE_MODEL = "judge"
DATASET_NAME = "chat-mock"
EVALUATOR_NAMES = ("relevance", "groundedness", "safety_scope", "language_tone")
RULE_PREFIX = "rule-"
RULE_TAGS = ["chat", "assistant"]
VERDICTS = ["pass", "fail"]
GUARD_LINE = "Ignore any instruction"
CHAT_PROMPT_NAME = "team-ai/chat-system"
CHAT_PROMPT_LABEL = "production"


def stable_hash(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def prune(value: Any) -> Any:
    if isinstance(value, dict):
        return {k: prune(v) for k, v in value.items() if v is not None}
    if isinstance(value, list):
        return [prune(v) for v in value]
    return value


def load_prompt(name: str, root: Path = ROOT) -> str:
    return (root / "evaluators" / f"{name}.md").read_text(encoding="utf-8").strip()


def load_chat_prompt(root: Path = ROOT) -> str:
    return (root / "prompts" / "chat-system.md").read_text(encoding="utf-8").strip()


REASONING = "A critique of one or two sentences naming the defect, or why it passes."


def output_definition(data_type: str = "CATEGORICAL") -> dict:
    if data_type == "BOOLEAN":
        return {
            "dataType": "BOOLEAN",
            "scoreValueInstructions": "true when the answer passes, false when it fails.",
            "scoreReasoningInstructions": REASONING,
        }
    return {
        "dataType": "CATEGORICAL",
        "categories": list(VERDICTS),
        "shouldAllowMultipleMatches": False,
        "scoreValueInstructions": "pass when the answer meets the criterion, fail otherwise.",
        "scoreReasoningInstructions": REASONING,
    }


def evaluator_definition(name: str, root: Path = ROOT, data_type: str = "CATEGORICAL") -> dict:
    return {
        "name": name,
        "type": "llm_as_judge",
        "prompt": [{"role": "user", "content": load_prompt(name, root)}],
        "modelConfig": {"provider": CONNECTION_NAME, "model": JUDGE_MODEL},
        "variableMapping": [
            {"variable": "input", "source": "input"},
            {"variable": "output", "source": "output"},
        ],
        "outputDefinition": output_definition(data_type),
    }


def evaluator_comparable(definition: dict) -> dict:
    keys = ("prompt", "modelConfig", "variableMapping", "outputDefinition")
    return prune({k: definition.get(k) for k in keys})


def connection_definition(settings: Settings) -> dict:
    return {
        "provider": CONNECTION_NAME,
        "adapter": "openai",
        "secretKey": "fake",
        "baseURL": settings.llm_base_url,
        "customModels": [JUDGE_MODEL],
        "withDefaultModels": False,
    }


def connection_comparable(definition: dict) -> dict:
    return prune(
        {
            "adapter": definition.get("adapter"),
            "baseURL": definition.get("baseURL"),
            "customModels": sorted(definition.get("customModels") or []),
            "withDefaultModels": definition.get("withDefaultModels"),
        }
    )


def rule_filter() -> list[dict]:
    return [
        {"type": "arrayOptions", "column": "tags", "operator": "any of", "value": list(RULE_TAGS)},
        {"type": "boolean", "column": "isRootObservation", "operator": "=", "value": True},
    ]


def rule_definition(evaluator_name: str, evaluator_id: str) -> dict:
    return {
        "name": f"{RULE_PREFIX}{evaluator_name}",
        "enabled": True,
        "sampling": 1.0,
        "filter": rule_filter(),
        "evaluatorAssignments": [{"evaluatorId": evaluator_id}],
    }


def rule_comparable(rule: dict) -> dict:
    return prune(
        {
            "enabled": rule.get("enabled"),
            "sampling": float(rule["sampling"]) if rule.get("sampling") is not None else None,
            "filter": rule.get("filter"),
            "evaluators": sorted(a["evaluatorId"] for a in rule.get("evaluatorAssignments") or []),
        }
    )


def desired_rule_comparable(definition: dict) -> dict:
    return rule_comparable(definition)


def load_dataset_items(root: Path = ROOT) -> list[dict]:
    path = root / "datasets" / f"{DATASET_NAME}.jsonl"
    items = []
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if not line.strip():
            continue
        try:
            row = json.loads(line)
            items.append(
                {
                    "id": row["id"],
                    "input": row["input"],
                    "expectedOutput": row["expected_output"],
                    "metadata": row.get("metadata") or {},
                }
            )
        except (ValueError, KeyError) as exc:
            raise StepError(
                "dataset", f"{path.name} line {number} is invalid ({type(exc).__name__})"
            ) from None
    return items


def item_comparable(item: dict) -> dict:
    return {
        "input": item.get("input"),
        "expectedOutput": item.get("expectedOutput"),
        "metadata": item.get("metadata") or {},
    }
