from pytest_bdd import scenarios

from tests.e2e.step_definitions.ai_http_routes_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.ccg_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.common_steps import *  # noqa: F403
from tests.e2e.step_definitions.group_c_steps import *  # noqa: F403

scenarios("ai/chat_copilot.feature")
