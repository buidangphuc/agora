from pytest_bdd import scenarios

from tests.e2e.step_definitions.cod_platform_share_steps import *  # noqa: F401,F403

scenarios("payment/cod_platform_share.feature")
