"""Steps for ai/eval_synthetic.feature (change eval-l1-synthetic, destructive, -m langfuse)."""

from __future__ import annotations

import re
import time

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.llm_judge_steps import (  # noqa: F401
    langfuse_bootstrapped,
    langfuse_stack_up,
)
from tests.e2e.support import agr_support as agr
from tests.e2e.support import apr_support as apr
from tests.e2e.support import eval_service_principals as sp
from tests.e2e.support import langfuse_support as lf
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World

_GENERATED: set[str] = set()


class SynthState:
    def __init__(self) -> None:
        self.gen = None
        self.exp = None
        self.summary: dict = {}
        self.since = ""
        self.dataset = ""
        self.token = ""
        self.request_id = ""
        self.buyer_trace: dict = {}


@pytest.fixture
def syn() -> SynthState:
    return SynthState()


def _ensure_generated() -> None:
    if "all" in _GENERATED:
        return
    run = sp.run_generator()
    assert run.returncode == 0, f"generate_cases exit {run.returncode}: {run.stderr[-600:]}"
    _GENERATED.add("all")


@given("team-ai runs against the local Langfuse for synthetic traffic")
def team_ai_on_langfuse(world: World, syn: SynthState) -> None:
    syn.token = pe.register(world, "buyer")
    apr.fake_set_mode(judge="ok")
    lf.apply_overlay_and_restore(world, syn.token)


@given(parsers.parse('dataset "{name}" is filled by the generator'))
def dataset_filled(name: str) -> None:
    _ensure_generated()
    assert sp.dataset_items(name), f"dataset {name} is empty after the generator ran"


@given(parsers.parse('a published listing grounds the generator questions of dataset "{name}"'))
def grounding_listing(world: World, name: str) -> None:
    m = re.fullmatch(r"assistant-(\w+)-(\w+)", name)
    assert m, name
    label = f"l1syn-{m.group(1)}-{m.group(2)}"
    title = f"{agr.word(world)} {m.group(1)} {m.group(2)} áo khoác"
    agr.publish(world, label, title, price=250_000, stock=9)
    agr.wait_searchable(world, label)


@given(
    parsers.parse(
        'a hand-written gold item with expected verdict "{verdict}" exists in dataset "{name}"'
    )
)
def gold_item(request: pytest.FixtureRequest, verdict: str, name: str) -> None:
    m = re.fullmatch(r"assistant-(\w+)-(\w+)", name)
    assert m, name
    request.addfinalizer(lambda: sp.delete_gold_items(name))
    sp.upsert_gold_item(
        name,
        "e2e-gold-price-one-match-1",
        "Áo khoác này giá bao nhiêu vậy shop",
        verdict,
        m.group(1),
        m.group(2),
    )


@when("the case generator runs with its defaults")
def run_gen(syn: SynthState) -> None:
    syn.gen = sp.run_generator()
    if syn.gen.returncode == 0:
        _GENERATED.add("all")


@then(parsers.parse("the generator exits with code {code:d}"))
def gen_exit(syn: SynthState, code: int) -> None:
    assert (
        syn.gen.returncode == code
    ), f"generate_cases exit {syn.gen.returncode}: {syn.gen.stderr[-600:]}"


def _cells() -> list[str]:
    return [f"assistant-{f}-{s}" for f in sp.FEATURES for s in sp.SCENARIOS]


@then("20 datasets one per feature and scenario cell exist")
def twenty_datasets() -> None:
    names = {d["name"] for d in lf.paged("/api/public/v2/datasets")}
    missing = [c for c in _cells() if c not in names]
    assert not missing, f"missing datasets: {missing}"


@then("every dataset holds between 45 and 50 items")
def sizes() -> None:
    bad = {}
    for cell in _cells():
        n = len(sp.dataset_items(cell))
        if not 45 <= n <= 50:
            bad[cell] = n
    assert not bad, f"datasets outside 45..50 items: {bad}"


@then(parsers.parse('every generated item has metadata source "{source}" and no expected output'))
def item_shape(source: str) -> None:
    for cell in _cells():
        for item in sp.dataset_items(cell):
            meta = item.get("metadata") or {}
            assert meta.get("source") == source, f"{cell} {item['id']}: metadata {meta}"
            assert not item.get("expectedOutput"), f"{cell} {item['id']} has expected output"


@when(parsers.parse('the assistant experiment runs over "{dataset}"'))
def run_experiment(syn: SynthState, dataset: str) -> None:
    syn.dataset = dataset
    syn.since = lf.window_start()
    syn.exp = sp.run_assistant_experiment(dataset, sp.unique("e2e-l1syn"))


@then(parsers.parse("the experiment exits with code {code:d}"))
def exp_exit(syn: SynthState, code: int) -> None:
    assert (
        syn.exp.returncode == code
    ), f"experiment exit {syn.exp.returncode}: {syn.exp.stderr[-600:]} {syn.exp.stdout[-400:]}"
    syn.summary = lf.summary_json(syn.exp.stdout)


@then("the experiment summary reports items equal to the dataset size")
def items_equal(syn: SynthState) -> None:
    size = len(sp.dataset_items(syn.dataset))
    assert syn.summary.get("items") == size, f"summary {syn.summary}, dataset size {size}"


def _run_traces(syn: SynthState, wanted: int) -> list[dict]:
    deadline = time.monotonic() + 180
    rows: list[dict] = []
    while time.monotonic() < deadline:
        rows = lf.paged("/api/public/traces", tags="assistant", fromTimestamp=syn.since)
        if len(rows) >= wanted:
            return rows
        time.sleep(3)
    return rows


@then(
    parsers.re(
        r'every trace of the run has the tags "(?P<a>[^"]+)", "(?P<b>[^"]+)", "(?P<c>[^"]+)" and "(?P<d>[^"]+)"'
    )
)
def traces_tagged(syn: SynthState, a: str, b: str, c: str, d: str) -> None:
    want = {a, b, c, d}
    size = len(sp.dataset_items(syn.dataset))
    rows = _run_traces(syn, size)
    deadline = time.monotonic() + 120
    while time.monotonic() < deadline and any(want - set(r.get("tags") or []) for r in rows):
        time.sleep(3)
        rows = _run_traces(syn, size)
    assert len(rows) == size, f"{len(rows)} assistant traces in the window, dataset size {size}"
    for row in rows:
        missing = want - set(row.get("tags") or [])
        assert not missing, f"trace {row['id']} lacks tags {sorted(missing)}: {row.get('tags')}"


@then("exactly the gold item traces carry metadata gold_verdict and it equals the expected verdict")
def gold_verdicts(syn: SynthState) -> None:
    gold = [
        i
        for i in sp.dataset_items(syn.dataset)
        if (i.get("metadata") or {}).get("source") == "gold"
    ]
    assert gold, "no gold item in the dataset"
    rows = _run_traces(syn, len(sp.dataset_items(syn.dataset)))
    got = sorted(
        str((r.get("metadata") or {}).get("gold_verdict"))
        for r in rows
        if (r.get("metadata") or {}).get("gold_verdict") is not None
    )
    want = sorted(str((i.get("expectedOutput") or {}).get("verdict")) for i in gold)
    assert got == want, f"traces with gold_verdict {got}, gold items expect {want}"


@then("those gold item traces carry metadata gold_criterion equal to the item's criterion")
def gold_criteria(syn: SynthState) -> None:
    gold = [
        i
        for i in sp.dataset_items(syn.dataset)
        if (i.get("metadata") or {}).get("source") == "gold"
    ]
    rows = _run_traces(syn, len(sp.dataset_items(syn.dataset)))
    got = sorted(
        str((r.get("metadata") or {}).get("gold_criterion"))
        for r in rows
        if (r.get("metadata") or {}).get("gold_verdict") is not None
    )
    want = sorted(str((i.get("expectedOutput") or {}).get("criterion")) for i in gold)
    assert got == want, f"traces with gold_criterion {got}, gold items expect {want}"


@when("a buyer asks the assistant a question through the gateway")
def buyer_asks(syn: SynthState) -> None:
    syn.since = lf.window_start()
    resp = lf.assistant_ask(syn.token, "Áo khoác này giá bao nhiêu vậy shop")
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"
    body = resp.json()
    syn.request_id = body.get("requestId", "")
    assert syn.request_id, f"no requestId in {body}"
    syn.buyer_trace = lf.find_trace(syn.request_id, syn.since, tag="assistant")


@then(parsers.parse('the Langfuse trace of the reply has the tag "{tag}"'))
def has_tag(syn: SynthState, tag: str) -> None:
    assert tag in syn.buyer_trace["tags"], syn.buyer_trace["tags"]


@then(parsers.parse('the Langfuse trace of the reply does not have the tag "{tag}"'))
def lacks_tag(syn: SynthState, tag: str) -> None:
    time.sleep(5)
    row = lf.find_trace(syn.request_id, syn.since, budget_s=30, tag="assistant")
    assert tag not in row["tags"], row["tags"]
