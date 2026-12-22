"""A buyer cannot force-fail their own order (port-edge-authz-residuals / edge-route-policy).

Black box through the gateway: a real buyer with a real Pending order calls ForceFailSaga with
their own token. The spec promises HTTP 403 and an untouched order (still Pending, stock held).
Reuses the order/inventory fixtures and the order and stock assertions of the OIC steps.
"""

from __future__ import annotations

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
