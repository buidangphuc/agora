from pytest_bdd import scenarios

from tests.e2e.step_definitions.chat_room_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.chat_seller_ownership_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.content_erasure_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401

scenarios("chat/chat_room_access.feature", "chat/chat_thread_listing.feature")
