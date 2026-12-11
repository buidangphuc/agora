from __future__ import annotations

import pytest

from app.modules.ai.evals.evaluators import EvalScore
from app.modules.ai.evals.l1_assertions import (
    LanguageEvaluator,
    NoRawIdsEvaluator,
    NoUngroundedFactsEvaluator,
    ScenarioOutcomeEvaluator,
)

CARDS = [
    {"listing_id": "l-1", "title": "Tai nghe Bluetooth A", "price": 350000},
    {"listing_id": "l-2", "title": "Tai nghe Bluetooth B", "price": 520000},
]
CLEAN = (
    "Mình tìm được **Tai nghe Bluetooth A** giá 350.000đ và "
    "**Tai nghe Bluetooth B** giá 520.000đ."
)


def _out(text: str, cards=CARDS, shown=None) -> dict:
    return {
        "reply_text": text,
        "cards": CARDS if shown is None else shown,
        "offered": cards,
    }


def _ctx(**kw) -> dict:
    return {"stock": {}, "lang": "vi", "known_titles": [], **kw}


def _run(evaluator, text: str, *, cards=CARDS, shown=None, **ctx) -> EvalScore:
    return evaluator.evaluate(output=_out(text, cards, shown), expected=_ctx(**ctx))


def test_evaluator_names_L1_GEN_1_to_5():
    assert NoRawIdsEvaluator().name == "no_raw_ids"
    assert NoUngroundedFactsEvaluator().name == "no_ungrounded_facts"
    assert LanguageEvaluator().name == "language"
    assert ScenarioOutcomeEvaluator().name == "scenario_outcome"


@pytest.mark.parametrize(
    "text",
    [
        "Mã 123e4567-e89b-12d3-a456-426614174000 nhé",
        "Sản phẩm l-1 đang bán",
        "Liên hệ a.b@example.com nhé",
        "Gọi +84901234567 nhé",
        "Gọi 0901234567 nhé",
        "Số 123456789 của bạn",
        "Số 123456789012 của bạn",
    ],
)
def test_no_raw_ids_rejects_each_pattern(text):
    score = _run(NoRawIdsEvaluator(), text)
    assert score.name == "no_raw_ids"
    assert score.passed is False


@pytest.mark.parametrize(
    "text",
    [
        CLEAN,
        "Giá 350.000đ, tổng 1.234.567.890 đồng",
        "Mã 12345678 ngắn",
        "Mã 1234567890123 dài",
        "Mã 1234567890 mười số",
    ],
)
def test_no_raw_ids_accepts_non_ids_L1_GEN_1(text):
    assert _run(NoRawIdsEvaluator(), text).passed is True


def test_no_raw_ids_failure_comment_is_informative_L1_GEN_1():
    score = _run(NoRawIdsEvaluator(), "Số 123456789 của bạn")
    assert score.passed is False
    assert score.comment


def test_price_not_on_cards_fails():
    score = _run(NoUngroundedFactsEvaluator(), "Chỉ 99.000đ thôi bạn ơi")
    assert score.name == "no_ungrounded_facts"
    assert score.passed is False


@pytest.mark.parametrize(
    "text",
    ["Giá 350.000đ", "Giá 520000 VND", "Giá 350,000₫", "Giá 350.000 vnđ"],
)
def test_price_on_cards_passes_L1_GEN_2(text):
    assert _run(NoUngroundedFactsEvaluator(), text).passed is True


def test_price_with_suffix_not_on_cards_fails_L1_GEN_2():
    assert _run(NoUngroundedFactsEvaluator(), "Giá 99000đ").passed is False


@pytest.mark.parametrize(
    "text",
    [
        "Sản phẩm còn hàng nhé",
        "Sản phẩm CÒN HÀNG nhé",
        "Hiện có sẵn ạ",
        "It is in stock",
        "Đã hết hàng rồi",
        "Hiện không còn hàng",
        "It is out of stock",
        "Còn 5 sản phẩm",
        "Còn 3 cái",
        "Còn 2 chiếc",
        "5 in stock",
    ],
)
def test_stock_claim_needs_fact(text):
    assert _run(NoUngroundedFactsEvaluator(), text).passed is False


def test_stock_claim_with_fact_passes_L1_GEN_3():
    score = _run(
        NoUngroundedFactsEvaluator(),
        "Tai nghe Bluetooth A còn hàng nhé",
        stock={"l-1": 4},
    )
    assert score.passed is True


def test_stock_safe_answer_is_not_a_claim_L1_GEN_3():
    text = "Mình chưa có thông tin về tình trạng còn hàng của sản phẩm này."
    assert _run(NoUngroundedFactsEvaluator(), text).passed is True


def test_language_vi():
    ev = LanguageEvaluator()
    assert _run(ev, "Mình tìm được sản phẩm phù hợp cho bạn").passed is True
    assert _run(ev, "Here is the product you asked for").passed is False
    assert _run(ev, "Mình tìm được 这个产品 cho bạn").passed is False
    assert _run(ev, "Mình tìm được товар cho bạn").passed is False
    assert _run(ev, "Mình tìm được sản phẩm").name == "language"


def test_language_vi_accepts_stopword_without_diacritic_L1_GEN_4():
    assert _run(LanguageEvaluator(), "toi tim duoc san pham cho ban").passed is True


def test_language_default_is_vi_L1_GEN_4():
    score = LanguageEvaluator().evaluate(
        output=_out("Here is the product you asked for"), expected={}
    )
    assert score.passed is False


@pytest.mark.parametrize("scenario", ["no_match", "out_of_scope"])
def test_scenario_outcome_rejects_cards_or_known_title_L1_GEN_5(scenario):
    ev = ScenarioOutcomeEvaluator()
    titles = ["Tai nghe Zeta"]
    ok = _run(ev, "Xin lỗi, mình chưa tìm thấy.", cards=[], shown=[],
              known_titles=titles)
    assert ok.passed is True
    with_cards = _run(ev, "Xin lỗi, mình chưa tìm thấy.", cards=[],
                      shown=CARDS, known_titles=titles)
    assert with_cards.passed is False
    leaked = _run(ev, "Có tai nghe ZETA đó bạn", cards=[], shown=[],
                  known_titles=titles)
    assert leaked.passed is False


def test_clean_grounded_reply_passes_all_generic_L1_GEN_5():
    results = [
        _run(NoRawIdsEvaluator(), CLEAN),
        _run(NoUngroundedFactsEvaluator(), CLEAN),
        _run(LanguageEvaluator(), CLEAN),
    ]
    assert [r.passed for r in results] == [True, True, True]
    assert all(isinstance(r, EvalScore) for r in results)
