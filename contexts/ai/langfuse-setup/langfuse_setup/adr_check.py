import re
from pathlib import Path

REQUIRED_SECTIONS = ("Context", "Decision", "Alternatives", "Consequences")

REQUIRED_STATEMENTS = {
    "status line": r"\*\*Status:\*\*",
    "MLflow tracks training runs and the model registry": r"MLflow[^.\n]*training runs[^.\n]*model registry",
    "Langfuse handles LLM runtime tracing, prompts and judging": r"Langfuse[^.\n]*runtime[^.\n]*tracing[^.\n]*judging",
    "judge exception to the team-ai rule": r"server-side judge is the only component[^.\n]*without going through team-ai",
    "no-raw-identifier rule": r"Langfuse must not receive raw person identifiers",
}


def missing_statements(text: str) -> list[str]:
    missing = []
    for section in REQUIRED_SECTIONS:
        if not re.search(rf"^##\s+{section}", text, re.MULTILINE):
            missing.append(f"section {section}")
    for label, pattern in REQUIRED_STATEMENTS.items():
        if not re.search(pattern, text, re.IGNORECASE):
            missing.append(label)
    return missing


def check_adr(path: Path) -> list[str]:
    return missing_statements(path.read_text(encoding="utf-8"))
