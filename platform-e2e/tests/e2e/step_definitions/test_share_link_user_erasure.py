from pytest_bdd import scenarios

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.step_definitions.share_link_integrity_steps import *  # noqa: F401,F403

scenarios("services/share_link_user_erasure.feature")
