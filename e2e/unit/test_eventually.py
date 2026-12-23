import httpx
import pytest

from tests.e2e.support.srm_support import eventually


def test_a_service_that_is_not_reachable_yet_is_polled_again():
    answers = [httpx.ConnectError("refused"), httpx.ReadError("reset"), True]

    def check():
        answer = answers.pop(0)
        if isinstance(answer, Exception):
            raise answer
        return answer

    assert eventually(check, "the service", 5.0, 0.0) is True


def test_a_service_that_stays_unreachable_is_named_in_the_failure():
    def check():
        raise httpx.ConnectError("refused")

    with pytest.raises(AssertionError, match="the service did not hold.*refused"):
        eventually(check, "the service", 0.0, 0.0)
