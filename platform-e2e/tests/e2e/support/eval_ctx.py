from __future__ import annotations

import random
import uuid
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_langfuse as elf
from tests.e2e.support import eval_stack as st

DEFAULT_BUDGET_S = st.SNAPSHOT_WAIT_S


@dataclass
class Served:
    task: dict
    seed: elf.Seed | None
    remaining: int
    verdict: str


class EvalCtx:
    def __init__(self, world) -> None:
        self.world = world
        self.principals: dict[str, g.Principal] = {}
        self.seeds: list[elf.Seed] = []
        self.by_question: dict[str, elf.Seed] = {}
        self.last: g.Result | None = None
        self.results: list[g.Result] = []
        self.batches: dict[str, str] = {}
        self.served: dict[str, list[Served]] = {}
        self.vars: dict[str, object] = {}
        self.current: dict[str, dict] = {}
        self.day = st.unique_past_day()
        self.seeded_ids: list[str] = []

    def principal(self, name: str) -> g.Principal:
        if name in self.principals:
            return self.principals[name]
        kind = name.split("-")[0].rstrip("0123456789").lower()
        if kind in ("labeler", "labeller"):
            p = g.labeler(g.new_id(f"e2e-{name}"))
        elif kind == "admin":
            p = g.admin(g.new_id(f"e2e-{name}"))
        elif kind == "buyer":
            p = g.buyer(g.new_id(f"e2e-{name}"))
        elif kind == "noscope":
            p = g.Principal(g.new_id(f"e2e-{name}"), "user", ())
        elif kind == "emptyid":
            p = g.Principal("", "user", (g.LABEL_SCOPE,))
        elif kind == "emptybuyer":
            p = g.Principal("", "user", (g.BUYER_SCOPE,))
        elif kind == "teamai":
            p = g.service_team_ai()
        elif kind == "adminonly":
            p = g.Principal(g.new_id(f"e2e-{name}"), "user", ("eval.admin",))
        else:
            raise AssertionError(f"unknown principal kind for {name!r}")
        self.principals[name] = p
        return p

    def set_principal(self, name: str, p: g.Principal) -> None:
        self.principals[name] = p

    def who(self, name: str | None) -> g.Principal | None:
        return None if name in (None, "", "nobody") else self.principal(name)

    def call(self, service: str, method: str, body: dict, who: str | None) -> g.Result:
        res = g.call(service, method, body, self.who(who))
        self.last = res
        self.results.append(res)
        return res

    def seed(
        self,
        n: int,
        *,
        feature: str = "price",
        scenario: str | None = "one_match",
        synthetic: bool = True,
        arm: str | None = None,
        gold: str | None = None,
        gold_criterion: str | None = None,
        guard_fail: bool = False,
        judge: dict[str, str] | None = None,
        hmac_user: str = "",
        ts: datetime | None = None,
        label: str = "Q",
        model: str | None = None,
        latency_ms: int | None = None,
        token_cost: float | None = None,
        extra_tags: tuple[str, ...] = (),
        wait: bool = True,
        request_id: str | None = None,
        question: str | None = None,
    ) -> list[elf.Seed]:
        out: list[elf.Seed] = []
        events: list[dict] = []
        when = ts or datetime.combine(
            self.day, datetime.min.time(), tzinfo=timezone.utc
        ) + timedelta(hours=12)
        for _ in range(n):
            tag = uuid.uuid4().hex[:10]
            s = elf.Seed(
                trace_id=str(uuid.uuid4()),
                request_id=request_id or f"req-{uuid.uuid4().hex[:16]}",
                question=question or f"{label}-{tag} which item should I buy",
                answer=f"{label}-{tag} answer text",
                feature=feature,
                scenario=scenario if synthetic else None,
                synthetic=synthetic,
                ts=when,
                arm=arm,
                hmac_user=hmac_user,
                gold_verdict=gold,
                gold_criterion=gold_criterion,
                guard_fail=guard_fail,
                judge=dict(judge or {}),
                latency_ms=latency_ms,
                token_cost=token_cost,
                cards=[
                    {
                        "title": f"Card {tag}",
                        "price": 100000,
                        "currency": "VND",
                        "image_url": f"http://img/{tag}.png",
                    }
                ],
            )
            events.append(elf.trace_event(s, model=model, extra_tags=extra_tags))
            for name, verdict in s.judge.items():
                events.append(elf.score_event(s.trace_id, name, verdict))
            out.append(s)
        elf.ingest(events)
        self.seeds += out
        for s in out:
            self.by_question[s.question] = s
        if out and not self.seeded_ids:
            self.world.add_cleanup(lambda: elf.delete_traces(self.seeded_ids))
        self.seeded_ids += [s.trace_id for s in out]
        if wait:
            self.wait_snapshotted(out)
        return out

    def wait_snapshotted(self, seeds: list[elf.Seed], budget_s: float = DEFAULT_BUDGET_S) -> None:
        ids = [s.trace_id for s in seeds]
        col = st.COLS["snapshot_trace_id"]

        def done() -> bool:
            n = 0
            for i in range(0, len(ids), 200):
                lit = ",".join(st.sql_lit(x) for x in ids[i : i + 200])
                n += st.count("eval_trace_snapshots", f"{col}::text IN ({lit})")
            return n >= len(ids)

        assert st.wait_until(
            done, budget_s, 2
        ), f"{len(ids)} traces not snapshotted within {budget_s:.0f}s"

    def is_snapshotted(self, seed: elf.Seed) -> bool:
        return (
            st.count(
                "eval_trace_snapshots",
                f"{st.COLS['snapshot_trace_id']}::text = {st.sql_lit(seed.trace_id)}",
            )
            > 0
        )

    def create_batch(self, who: str, key: str | None = None, **kw) -> g.Result:
        body = batch_body(**kw)
        res = self.call(g.ADMIN, "CreateBatch", body, who)
        if res.ok and key:
            self.batches[key] = res.body["batchId"]
        return res

    def report(self, key_or_id: str, who: str = "admin-root") -> dict:
        batch_id = self.batches.get(key_or_id, key_or_id)
        res = g.call(g.ADMIN, "GetBatchReport", {"batchId": batch_id}, self.who(who))
        assert res.ok, f"GetBatchReport failed {res.code} {res.message}"
        return res.body

    def next_task(self, who: str) -> g.Result:
        res = self.call(g.LABELING, "NextTask", {}, who)
        if res.ok and res.body.get("task"):
            self.current[who] = res.body["task"]
        return res

    def submit(
        self, who: str, task_id: str, verdict: str, critique: str = "", edited: str = ""
    ) -> g.Result:
        body = {"taskId": task_id, "verdict": verdict, "critique": critique, "editedAnswer": edited}
        return self.call(g.LABELING, "SubmitLabel", body, who)

    def drain(
        self, who: str, decide=None, limit: int = 5000, key: str | None = None
    ) -> list[Served]:
        served: list[Served] = []
        for _ in range(limit):
            res = self.next_task(who)
            assert res.ok, f"NextTask failed {res.code} {res.message}"
            task = res.body.get("task")
            if not task:
                break
            seed = self.by_question.get(task["question"])
            verdict, critique, edited = decide(task, seed) if decide else ("VERDICT_PASS", "", "")
            sub = self.submit(who, task["taskId"], verdict, critique, edited)
            assert sub.ok, f"SubmitLabel failed {sub.code} {sub.message}"
            served.append(Served(task, seed, int(res.body.get("remaining", 0)), verdict))
        if key:
            self.served[key] = served
        return served


def batch_body(
    size: int = 20,
    criterion: str = "relevance",
    audience: str = "AUDIENCE_SYNTHETIC",
    features: list[str] | None = None,
    gold: float = 0.0,
    repeat: float = 0.0,
    double: float = 0.0,
) -> dict:
    return {
        "size": size,
        "criterion": criterion,
        "audience": audience,
        "features": features or [],
        "goldRatio": gold,
        "repeatRatio": repeat,
        "doubleRatio": double,
    }


def parse_kv(text: str) -> dict:
    out: dict = {}
    for part in text.split():
        key, _, value = part.partition("=")
        out[key] = value
    return out


def batch_kwargs(args: str) -> dict:
    kv = parse_kv(args)
    kw: dict = {}
    if "size" in kv:
        kw["size"] = int(kv["size"])
    if "criterion" in kv:
        kw["criterion"] = kv["criterion"]
    if "audience" in kv:
        aud = kv["audience"]
        kw["audience"] = (
            int(aud)
            if aud.isdigit()
            else (aud if aud.startswith("AUDIENCE_") else f"AUDIENCE_{aud.upper()}")
        )
    if "features" in kv:
        kw["features"] = [f for f in kv["features"].split(",") if f]
    for src, dst in (("gold", "gold"), ("repeat", "repeat"), ("double", "double")):
        if src in kv:
            kw[dst] = float(kv[src])
    return kw


def coin() -> random.Random:
    return random.Random()
