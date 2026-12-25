import pytest

from app.modules.business.ai_assistant.grounding import parse_max_price

LIMIT = 20_000


def _decimal(value: int, factor: int, mark: str) -> str:
    whole, rest = divmod(value, factor)
    if rest == 0:
        return str(whole)
    return f"{whole}{mark}{str(rest).zfill(len(str(factor)) - 1).rstrip('0')}"


@pytest.mark.parametrize("mark", [",", "."])
@pytest.mark.parametrize("unit", [" triệu", "tr", " trieu"])
def test_a_budget_in_millions_is_exact(unit: str, mark: str) -> None:
    wrong = {
        phrase: parsed
        for thousands in range(1, LIMIT + 1)
        if (
            parsed := parse_max_price(
                phrase := f"dưới {_decimal(thousands, 1000, mark)}{unit}"
            )
        )
        != thousands * 1000
    }
    assert wrong == {}


@pytest.mark.parametrize("mark", [",", "."])
@pytest.mark.parametrize("unit", ["k", " nghìn", " ngàn"])
def test_a_budget_in_thousands_is_exact(unit: str, mark: str) -> None:
    wrong = {
        phrase: parsed
        for dong in range(10, LIMIT * 10, 10)
        if (
            parsed := parse_max_price(
                phrase := f"dưới {_decimal(dong, 1000, mark)}{unit}"
            )
        )
        != dong
    }
    assert wrong == {}


@pytest.mark.parametrize("mark", [",", "."])
def test_thousands_separators_without_a_unit_are_dropped(mark: str) -> None:
    for amount in [*range(1_000, LIMIT, 7), 1_000_000, 4_100_000, 1_234_567_890]:
        written = f"{amount:,}".replace(",", mark)
        assert parse_max_price(f"dưới {written}") == amount


@pytest.mark.parametrize("currency", ["đ", " đ", "₫", " đồng", " VND", "vnđ"])
@pytest.mark.parametrize(
    ("written", "amount"),
    [("500.000", 500_000), ("500,000", 500_000), ("500000", 500_000), ("99k", 99_000)],
)
def test_the_currency_does_not_change_the_budget(
    written: str, amount: int, currency: str
) -> None:
    assert parse_max_price(f"tai nghe dưới {written}{currency}") == amount


def test_a_number_that_is_no_price_is_not_cut_to_a_budget() -> None:
    assert parse_max_price("xe chạy dưới 500.000km") is None
