from pytest_bdd import scenarios

from tests.e2e.step_definitions.auth_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.buyer_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.logout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.session_continuity_steps import *  # noqa: F403

scenarios("../features/auth/logout_flow.feature")
