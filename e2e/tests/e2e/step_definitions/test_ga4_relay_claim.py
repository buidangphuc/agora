from pytest_bdd import scenarios

from tests.e2e.step_definitions.account_deletion_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.ga4_purchase_relay_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.ga4_relay_claim_steps import *  # noqa: F401,F403

scenarios("analytics/ga4_relay_claim.feature")
