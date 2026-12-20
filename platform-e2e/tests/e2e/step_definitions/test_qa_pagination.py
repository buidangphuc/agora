from pytest_bdd import scenarios

from tests.e2e.step_definitions.content_erasure_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.step_definitions.qa_pagination_steps import *  # noqa: F401,F403

scenarios("engagement/qa_pagination.feature")
