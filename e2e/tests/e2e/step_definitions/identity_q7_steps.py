from __future__ import annotations

import os
import time
from datetime import datetime, timezone


from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal
from src.utils import data as fake
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

GET_MY_ACCOUNT = f"{ue.IDENTITY}.AuthService/GetMyAccount"
USER_REGISTERED = "platform.identity.v1.UserRegistered"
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




def _parse_ts(value: str) -> float:
    base, _, rest = value.rstrip("Z").partition(".")
    frac = (rest[:6]).ljust(6, "0") if rest else "000000"
    dt = datetime.strptime(f"{base}.{frac}", "%Y-%m-%dT%H:%M:%S.%f").replace(tzinfo=timezone.utc)
    return dt.timestamp()




































