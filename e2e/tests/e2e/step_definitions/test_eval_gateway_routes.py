from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_gateway_routes_steps import *  # noqa: F401,F403

scenarios("../features/security/eval_gateway_routes.feature")
