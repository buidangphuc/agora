"""Admin order operations need order.admin (authz-residuals-2: auth, order-read-access).

Black box through the gateway with distinct real users (seller, buyer b1, buyer b2). The
"admin without order.admin" caller is a token signed with the LOCAL dev identity key carrying
only the `admin` scope (edge_tokens.sign_dev_token): it passes the gateway's admin policy, so
only the order service's own check can refuse it. Everything else (orders, stock, order status)
reuses the OIC steps.
"""

from __future__ import annotations

import base64
import json

from pytest_bdd import given, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.pear_authz_edge_steps import *  # noqa: F401,F403
from tests.e2e.support import oic_order_support as s


def _scopes(token: str) -> list[str]:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return list(json.loads(base64.urlsafe_b64decode(payload)).get("scopes") or [])


@given("the seeded admin for the order-scope checks")
def seeded_admin(oic):
    s.login_admin(oic)


@when("the seeded admin calls GetSagaState on the order")
def admin_get_saga(oic):
    oic.responses["last"] = s.post(
        oic, oic.actors["admin"], s.ORDER, "GetSagaState", {"orderId": oic.orders["order"]}
    )


@then("the saga response is for that order")
def saga_for_order(oic):
    body = s.ok(oic.responses["last"])
    assert body.get("orderId") == oic.orders["order"], body
