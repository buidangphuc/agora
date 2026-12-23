"""Steps of the price-breakdown scenarios in order/order_events_published.feature
(change order-paid-price-breakdown, initiative monetization).

Black box: the order is placed and paid online through the gateway, the OrderPaidEvent is read
from the real `order.events` topic and compared with what GetOrder reports for the same order.
Stack-gated: needs the broker (`KAFKA_BROKERS`) and confluent-kafka in the runner.
"""

from __future__ import annotations

from tests.e2e.step_definitions.order_multishop_checkout_steps import *  # noqa: F401,F403
