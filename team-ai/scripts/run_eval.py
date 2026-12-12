"""Eval gate for the completions surface.

Runs the JSONL dataset against the real CompletionService (echo handler by
default — swap in your product handler when you fork) and FAILS (exit != 0)
when the pass rate drops below --min-score.

Per-case evaluator selection via metadata.evaluator: exact | contains |
judge. Judge cases need JUDGE_CHAT_MODEL (+ the [ai] extra); without it they
are SKIPPED so the gate stays hermetic in CI.

    python -m scripts.run_eval                    # default dataset + 0.8 gate
    python -m scripts.run_eval --cases evals/x.jsonl --min-score 0.9
"""

from __future__ import annotations

import argparse
import asyncio
import json
import re
import sys
from decimal import Decimal
from fractions import Fraction
from pathlib import Path

from app.core.config import get_settings
from app.core.redaction import RedactionPolicy
from app.modules.ai.evals.evaluators import (
    CallableEvaluator,
    ContainsEvaluator,
    Evaluator,
    ExactMatchEvaluator,
    build_llm_judge,
)
from app.modules.ai.evals.l1_assertions import (
    LanguageEvaluator,
    NoRawIdsEvaluator,
    NoUngroundedFactsEvaluator,
    ScenarioOutcomeEvaluator,
)
from app.modules.ai.evals.runner import (
    EvalCase,
    EvalTargetResult,
    evaluate_one,
    load_jsonl_cases,
)
from app.modules.business.ai_assistant.adapters.listing import ListingFacts
from app.modules.business.ai_assistant.copilot import ChatCopilotService
from app.modules.business.ai_assistant.copilot_llm import (
    claims_availability,
    promises_delivery,
    says_out_of_stock,
)
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.schemas import (
    ChatCopilotRequest,
    ProductCard,
    ShoppingAssistantRequest,
)
from app.modules.business.ai_assistant.shopping import (
    MockAssistantReplier,
    ShoppingAssistantService,
)
from app.modules.business.completions.handlers.echo import EchoCompletionHandler
from app.modules.business.completions.schemas import CompletionRequest
from app.modules.business.completions.service import CompletionService
from scripts.run_history import record_eval_run

DEFAULT_CASES = "evals/completions_smoke.jsonl"
FEATURES = ("price", "stock", "returns", "cod", "general")
SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")
NO_RESULT_SCENARIOS = ("no_match", "out_of_scope")


class ConfigError(Exception):
    pass


# The eval target — swap the handler for your product's when you fork.
_completion_service = CompletionService(EchoCompletionHandler())


class _CaseGrounding:
    def __init__(self, cards: list[ProductCard]) -> None:
        self._cards = cards

    async def ground(self, query: str) -> GroundedCards:
        return GroundedCards(cards=self._cards)


async def _assistant_target(case: EvalCase) -> EvalTargetResult:
    cards = [ProductCard(**c) for c in case.input.get("cards", [])]
    service = ShoppingAssistantService(
        _CaseGrounding(cards),  # type: ignore[arg-type]
        MockAssistantReplier(),
        redaction=RedactionPolicy(mode="redacted"),
    )
    answer = await service.answer(
        ShoppingAssistantRequest(message=case.input["message"])
    )
    return EvalTargetResult(
        output={
            "reply_text": answer.reply_text,
            "cards": [c.model_dump() for c in answer.product_cards],
            "offered": [c.model_dump() for c in cards],
        }
    )


class _CaseListing:
    def __init__(self, facts: ListingFacts | None) -> None:
        self._facts = facts

    async def get(self, listing_id: str, *, timeout_s: float) -> ListingFacts | None:
        return self._facts


def _build_copilot(listing: _CaseListing) -> ChatCopilotService:
    return ChatCopilotService(
        redaction=RedactionPolicy(mode="redacted"), listing=listing
    )


async def _copilot_target(case: EvalCase) -> EvalTargetResult:
    raw = case.input.get("facts")
    facts = ListingFacts(**raw) if raw else None
    copilot = _build_copilot(_CaseListing(facts))
    response = await copilot.suggest(
        ChatCopilotRequest(
            buyer_message=case.input["message"],
            seller_id=case.input["seller_id"],
            listing_id=case.input["listing_id"],
        )
    )
    return EvalTargetResult(
        output={
            "drafts": response.quick_replies,
            "facts": raw,
            "seller_id": case.input["seller_id"],
        }
    )


def _is_copilot_grounded(output: dict, expected: object) -> bool:
    facts = output["facts"]
    in_stock = bool(
        facts
        and facts.get("published")
        and facts.get("seller_id") == output["seller_id"]
        and facts.get("stock", 0) > 0
    )
    for draft in output["drafts"]:
        if promises_delivery(draft):
            return False
        if claims_availability(draft) and not in_stock:
            return False
        if in_stock and says_out_of_stock(draft):
            return False
    return True


def _is_grounded(output: dict, expected: object) -> bool:
    cards = [ProductCard(**c) for c in output["cards"]]
    if cards != [ProductCard(**c) for c in output["offered"]]:
        return False
    text = output["reply_text"]
    if not cards:
        return "**" not in text
    titles = {c.title.casefold() for c in cards}
    prices = {str(c.price) for c in cards}
    for bold in re.findall(r"\*\*(.+?)\*\*", text):
        key = bold.strip().casefold()
        digits = re.sub(r"[.,đ₫]|vnđ|vnd", "", key)
        if key not in titles and digits not in prices:
            return False
    return cards[0].title in text


async def _target(case: EvalCase) -> EvalTargetResult:
    if case.metadata.get("evaluator") in ("grounded", "l1"):
        return await _assistant_target(case)
    if case.metadata.get("evaluator") == "copilot_grounded":
        return await _copilot_target(case)
    result = await _completion_service.complete(CompletionRequest(**case.input))
    return EvalTargetResult(output=result.content)


def _build_evaluators(settings=None) -> dict[str, Evaluator | None]:
    settings = settings or get_settings()
    judge: Evaluator | None = None
    if settings.JUDGE_CHAT_MODEL:
        judge = build_llm_judge(settings)
    return {
        "exact": ExactMatchEvaluator(),
        "contains": ContainsEvaluator(),
        "grounded": CallableEvaluator(name="grounded", evaluate=_is_grounded),
        "copilot_grounded": CallableEvaluator(
            name="copilot_grounded", evaluate=_is_copilot_grounded
        ),
        "judge": judge,
    }


def _validate_l1_case(case: EvalCase) -> None:
    feature = case.metadata.get("feature")
    scenario = case.metadata.get("scenario")
    if feature not in FEATURES:
        raise ConfigError(
            f"case {case.id}: invalid or missing metadata field feature: {feature!r}"
        )
    if scenario not in SCENARIOS:
        raise ConfigError(
            f"case {case.id}: invalid or missing metadata field scenario: {scenario!r}"
        )
    if scenario in NO_RESULT_SCENARIOS and not case.input.get("known_titles"):
        raise ConfigError(
            f"case {case.id}: field known_titles is required for scenario {scenario}"
        )


def _load_thresholds(path: str) -> dict[str, Fraction]:
    try:
        raw = json.loads(Path(path).read_text(), parse_float=Decimal)
    except (OSError, ValueError) as exc:
        raise ConfigError(f"thresholds {path}: cannot read: {exc}") from exc
    if not isinstance(raw, dict) or "default" not in raw:
        raise ConfigError(f"thresholds {path}: key default is required")
    rates: dict[str, Fraction] = {}
    for key, value in raw.items():
        if isinstance(value, bool) or not isinstance(value, int | Decimal):
            raise ConfigError(f"thresholds {path}: key {key} is not a number")
        rate = Fraction(value)
        if not 0 <= rate <= 1:
            raise ConfigError(f"thresholds {path}: key {key} must be within 0..1")
        rates[key] = rate
    return rates


def _thresholds_path(args: argparse.Namespace) -> str:
    explicit = getattr(args, "thresholds", None)
    if explicit:
        return explicit
    sibling = Path(args.cases).with_name(Path(args.cases).stem + "_thresholds.json")
    if not sibling.is_file():
        raise ConfigError(f"thresholds {sibling}: file not found")
    return str(sibling)


def _l1_evaluators(case: EvalCase) -> list[Evaluator]:
    evaluators: list[Evaluator] = [
        NoRawIdsEvaluator(),
        NoUngroundedFactsEvaluator(),
        LanguageEvaluator(),
    ]
    if case.metadata["scenario"] in NO_RESULT_SCENARIOS:
        evaluators.append(ScenarioOutcomeEvaluator())
    return evaluators


def _l1_expected(case: EvalCase) -> dict:
    return {
        "stock": case.input.get("stock") or {},
        "lang": case.input.get("lang") or case.metadata.get("lang") or "vi",
        "known_titles": case.input.get("known_titles") or [],
    }


def _cell() -> dict:
    return {"scored": 0, "passed": 0}


async def _run(args: argparse.Namespace, settings=None) -> int:
    try:
        cases = load_jsonl_cases(args.cases)
    except (OSError, ValueError) as exc:
        print(f"cases {args.cases}: cannot read: {exc}", file=sys.stderr)
        return 2
    l1_cases = [c for c in cases if c.metadata.get("evaluator") == "l1"]
    thresholds: dict[str, Fraction] = {}
    try:
        for case in l1_cases:
            _validate_l1_case(case)
        if l1_cases:
            path = _thresholds_path(args)
            thresholds = _load_thresholds(path)
            for feature in sorted({c.metadata["feature"] for c in l1_cases}):
                if feature not in thresholds and "default" not in thresholds:
                    raise ConfigError(
                        f"thresholds {path}: no entry for feature {feature}"
                    )
    except ConfigError as exc:
        print(str(exc), file=sys.stderr)
        return 2
    evaluators = _build_evaluators(settings)

    scored = passed = skipped = 0
    failures: list[str] = []
    features: dict[str, dict] = {}
    for case in cases:
        kind = case.metadata.get("evaluator", "exact")
        is_l1 = kind == "l1"
        if is_l1:
            case_evaluators = _l1_evaluators(case)
            expected = _l1_expected(case)
        else:
            evaluator = evaluators.get(kind)
            if evaluator is None:
                skipped += 1
                continue
            case_evaluators = [evaluator]
            expected = case.expected
        target_result = await _target(case)
        scores = await evaluate_one(
            output=target_result.output,
            expected=expected,
            evaluators=case_evaluators,
        )
        for score in scores:
            scored += 1
            if score.passed:
                passed += 1
            else:
                failures.append(f"{case.id} [{score.name}] {score.comment or ''}")
            if is_l1:
                body = features.setdefault(
                    case.metadata["feature"], {**_cell(), "scenarios": {}}
                )
                cell = body["scenarios"].setdefault(case.metadata["scenario"], _cell())
                for counter in (body, cell):
                    counter["scored"] += 1
                    counter["passed"] += int(score.passed)

    breached: list[str] = []
    for feature, body in sorted(features.items()):
        tolerated = thresholds.get(feature, thresholds.get("default"))
        if tolerated is None:
            continue
        body["tolerated"] = round(float(tolerated), 4)
        failed = body["scored"] - body["passed"]
        if Fraction(failed, body["scored"]) > tolerated:
            breached.append(feature)

    for body in features.values():
        body["pass_rate"] = round(body["passed"] / body["scored"], 4)
        for cell in body["scenarios"].values():
            cell["pass_rate"] = round(cell["passed"] / cell["scored"], 4)

    rate = (passed / scored) if scored else 0.0
    summary = {
        "cases": len(cases),
        "scored": scored,
        "passed": passed,
        "skipped_judge": skipped,
        "pass_rate": round(rate, 4),
        "min_score": args.min_score,
        "failures": failures,
    }
    if l1_cases:
        summary["features"] = features
        summary["breached"] = breached
    print(json.dumps(summary, sort_keys=True, ensure_ascii=False))
    if l1_cases:
        suite = getattr(args, "suite", None) or Path(args.cases).stem
        await record_eval_run(suite, features)
    return 0 if rate >= args.min_score and not breached else 1


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--cases", default=DEFAULT_CASES)
    parser.add_argument("--min-score", type=float, default=0.8)
    parser.add_argument("--thresholds", default=None)
    parser.add_argument("--suite", default=None)
    args = parser.parse_args(argv)
    raise SystemExit(asyncio.run(_run(args)))


if __name__ == "__main__":
    main()
