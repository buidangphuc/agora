from __future__ import annotations

import os
import time
from datetime import datetime, timezone

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal
from src.utils import data as fake
from tests.e2e.flows import wait_for_gateway
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.srm_support import eventually
from tests.e2e.support.world import World

GET_MY_ACCOUNT = f"{ue.IDENTITY}.AuthService/GetMyAccount"
USER_REGISTERED = "platform.identity.v1.UserRegistered"
EVENT_WAIT_S = 20.0
QUIET_S = 6.0


def _x(world: World) -> dict:
    return world.state.extra


def _container(env: str, default: str) -> str:
    return os.getenv(env, default)


class RegisteredTap:
    TOPIC = "identity.events"

    def __init__(self) -> None:
        from confluent_kafka import Consumer, TopicPartition

        self._consumer = Consumer(
            {
                "bootstrap.servers": os.getenv("KAFKA_BROKERS", "localhost:19092"),
                "group.id": f"e2e-q7-{time.time_ns()}",
                "enable.auto.commit": False,
            }
        )
        meta = self._consumer.list_topics(self.TOPIC, timeout=15)
        assigns = []
        for p in meta.topics[self.TOPIC].partitions:
            _, high = self._consumer.get_watermark_offsets(
                TopicPartition(self.TOPIC, p), timeout=15
            )
            assigns.append(TopicPartition(self.TOPIC, p, high))
        self._consumer.assign(assigns)
        self.seen: list[dict] = []

    def _drain(self, wait_s: float) -> None:
        deadline = time.monotonic() + wait_s
        while time.monotonic() < deadline:
            msg = self._consumer.poll(0.5)
            if msg is None or msg.error():
                continue
            env = ue._fields(msg.value())
            if env.get(2, [b""])[0].decode() != USER_REGISTERED:
                continue
            payload = ue._fields(env[7][0])
            registered = ue._fields(payload[3][0]).get(1, [0])[0] if 3 in payload else 0
            self.seen.append(
                {
                    "key": (msg.key() or b"").decode(errors="ignore"),
                    "event_id": env.get(1, [b""])[0].decode(),
                    "user_id": payload.get(1, [b""])[0].decode(),
                    "referral_code": payload.get(2, [b""])[0].decode(),
                    "registered_at": registered,
                }
            )

    def for_user(self, user_id: str, wait_s: float, at_least: int = 1) -> list[dict]:
        deadline = time.monotonic() + wait_s
        while time.monotonic() < deadline:
            found = [e for e in self.seen if e["user_id"] == user_id]
            if len(found) >= at_least:
                return found
            self._drain(1.0)
        return [e for e in self.seen if e["user_id"] == user_id]

    def settle(self, wait_s: float) -> None:
        self._drain(wait_s)

    def close(self) -> None:
        self._consumer.close()


def _tap(world: World) -> RegisteredTap:
    x = _x(world)
    if "tap" not in x:
        x["tap"] = RegisteredTap()
        world.add_cleanup(x["tap"].close)
    return x["tap"]


def _register(
    world: World,
    username: str | None = None,
    code: str | None = None,
    extra: dict | None = None,
    role: str = "buyer",
) -> dict:
    _tap(world)
    username = username or fake.unique_username("q7reg")
    body: dict = {
        "username": username,
        "password": get_settings().seed_password,
        "role": role,
        **legal.versions(),
    }
    if code is not None:
        body["referralCode"] = code
    if extra:
        body.update(extra)
    started = time.perf_counter()
    resp = ue.call(ep.AUTH_REGISTER, body)
    elapsed = time.perf_counter() - started
    token = ue.body_of(resp).get("token", "") if resp.status_code == 200 else ""
    result = {
        "username": username,
        "code": code,
        "resp": resp,
        "elapsed_s": elapsed,
        "token": token,
        "user_id": ue.user_id_of(token) if token else "",
        "registered_wall": time.time(),
    }
    _x(world).setdefault("regs", []).append(result)
    return result


def _last(world: World) -> dict:
    return _x(world)["regs"][-1]


def _shape(value):
    if isinstance(value, dict):
        return {k: _shape(v) for k, v in sorted(value.items())}
    if isinstance(value, list):
        return [_shape(v) for v in value[:1]]
    return type(value).__name__


def _event_for(world: World, reg: dict) -> dict:
    events = _tap(world).for_user(reg["user_id"], EVENT_WAIT_S)
    assert events, f"no UserRegistered event for user {reg['user_id']} within {EVENT_WAIT_S}s"
    return events[0]


def _parse_ts(value: str) -> float:
    base, _, rest = value.rstrip("Z").partition(".")
    frac = (rest[:6]).ljust(6, "0") if rest else "000000"
    dt = datetime.strptime(f"{base}.{frac}", "%Y-%m-%dT%H:%M:%S.%f").replace(tzinfo=timezone.utc)
    return dt.timestamp()


def _account_of(token: str) -> httpx.Response:
    return ue.call(GET_MY_ACCOUNT, {}, token)


@when(parsers.parse('a visitor registers a new username with referral code "{code}"'))
def when_register_with_code(world: World, code: str) -> None:
    _register(world, code=code)


@then("Register succeeds")
def then_register_succeeds(world: World) -> None:
    resp = _last(world)["resp"]
    assert resp.status_code == 200, f"Register answered {resp.status_code}: {resp.text}"
    assert _last(world)["user_id"], "Register returned no token to read the user id from"


@then("Register succeeds with the same response shape as without a code")
def then_register_same_shape(world: World) -> None:
    then_register_succeeds(world)
    reg = _last(world)
    baseline = _register(world)
    assert baseline["resp"].status_code == 200, baseline["resp"].text
    assert _shape(reg["resp"].json()) == _shape(
        baseline["resp"].json()
    ), f"response shape differs: {reg['resp'].text[:300]} vs {baseline['resp'].text[:300]}"
    _x(world)["regs"].remove(baseline)


@then(parsers.parse('the UserRegistered event for the new user carries referral code "{code}"'))
def then_event_code(world: World, code: str) -> None:
    reg = _last(world)
    assert reg["user_id"], f"Register failed: {reg['resp'].status_code} {reg['resp'].text}"
    event = _event_for(world, reg)
    assert (
        event["referral_code"] == code
    ), f"payload code {event['referral_code']!r}, wanted {code!r}"
    assert event["key"] == reg["user_id"]


@then("exactly one UserRegistered event for the new user is published")
def then_exactly_one(world: World) -> None:
    reg = _last(world)
    _event_for(world, reg)
    tap = _tap(world)
    tap.settle(QUIET_S)
    events = [e for e in tap.seen if e["user_id"] == reg["user_id"]]
    assert len(events) == 1, f"{len(events)} UserRegistered events for {reg['user_id']}"


@then("its registered_at is within 5 seconds of the account's created_at")
def then_registered_at_close(world: World) -> None:
    reg = _last(world)
    event = _event_for(world, reg)
    resp = _account_of(reg["token"])
    assert resp.status_code == 200, resp.text
    created = _parse_ts(ue.body_of(resp)["createdAt"])
    assert abs(event["registered_at"] - created) <= 5, (event["registered_at"], created)


def _stop_targets() -> list[str]:
    return [
        _container("PLP_REFERRAL_CONTAINER", "agora-referral-1"),
        _container("PLP_PROMOTION_CONTAINER", "agora-promotion-1"),
        _container("REDPANDA_CONTAINER", "agora-redpanda-1"),
    ]


def _wait_downstream_answers() -> None:
    """Callers keep a failed connection for a while, so ask through the ones the next scenario uses."""
    buyer, seller = ue.register_user("buyer", "q7_back"), ue.register_user("seller", "q7_back")
    draft = {"title": "q7 back", "categoryId": "cat-electronics", "price": 1000, "stock": 1}
    calls = (
        ("/platform.referral.v1.ReferralService/CreateReferralCode", {}, buyer["token"]),
        ("/platform.listing.v1.ListingService/CreateListing", {"listing": draft}, seller["token"]),
    )
    for call in calls:
        eventually(lambda call=call: ue.call(*call).status_code == 200, f"{call[0]} again", 150.0)


@given("referral, promotion and Kafka are stopped")
def given_downstream_stopped(world: World) -> None:
    _tap(world)
    stopped: list[str] = []

    def restore() -> None:
        for name in reversed(stopped):
            pe.docker("start", name, check=False)
        wait_for_gateway(get_settings().gateway_url)
        _wait_downstream_answers()

    world.add_cleanup(restore)
    for name in _stop_targets():
        pe.docker("stop", name)
        stopped.append(name)


@then("Register succeeds within the existing Register latency budget")
def then_within_budget(world: World) -> None:
    then_register_succeeds(world)
    budget = float(os.getenv("REGISTER_LATENCY_BUDGET_S", "3.0"))
    assert _last(world)["elapsed_s"] <= budget, f"Register took {_last(world)['elapsed_s']:.2f}s"


@when("Kafka is started again")
def when_kafka_started(world: World) -> None:
    pe.docker("start", _container("REDPANDA_CONTAINER", "agora-redpanda-1"))


def _register_role(world: World, role: str, key: str) -> None:
    user = ue.register_user(role, f"q7_{role}")
    user["registered_wall"] = time.time()
    _x(world)[key] = user


@given("a registered buyer")
def given_buyer(world: World) -> None:
    _register_role(world, "buyer", "buyer")


@given("a registered seller")
def given_seller(world: World) -> None:
    _register_role(world, "seller", "seller")


@when("the buyer calls GetMyAccount through the gateway")
def when_buyer_account(world: World) -> None:
    _x(world)["account"] = _account_of(_x(world)["buyer"]["token"])


@then("the response user id is that buyer's id")
def then_own_id(world: World) -> None:
    resp = _x(world)["account"]
    assert resp.status_code == 200, resp.text
    assert ue.body_of(resp)["userId"] == _x(world)["buyer"]["id"]


@then("created_at is within 5 seconds of the registration time")
def then_created_at(world: World) -> None:
    created = _parse_ts(ue.body_of(_x(world)["account"])["createdAt"])
    assert abs(created - _x(world)["buyer"]["registered_wall"]) <= 5, created
