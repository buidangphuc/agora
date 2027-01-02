import json
from pathlib import Path

from app.modules.business.ai_assistant.copilot import MAX_MESSAGE_CHARS as COPILOT_CHARS
from app.modules.business.ai_assistant.schemas import MAX_MESSAGE_CHARS

LIMITS = Path(__file__).parents[5] / "contracts" / "testdata" / "field-limits.json"


def test_the_field_limits_of_the_file_are_the_limits_of_the_service():
    limits = json.loads(LIMITS.read_text(encoding="utf-8"))
    got = {key: value for key, value in limits.items() if key.startswith("ai.")}

    assert COPILOT_CHARS == MAX_MESSAGE_CHARS
    assert got == {
        "ai.assistant_message": {"max": MAX_MESSAGE_CHARS, "unit": "characters"}
    }
