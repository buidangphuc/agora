"""The payout queue steps find a paid payout by its transfer code and count audit events late."""

from unittest.mock import MagicMock

import pytest

import src.core  # noqa: F401
from tests.e2e.step_definitions import payout_queue_steps as steps


def test_a_returned_payout_is_found_by_its_transfer_code(monkeypatch):
    page = MagicMock()
    plp = MagicMock()
    plp.data = {"api_payout": {"id": "p1", "name": "E2E X", "code": "AGRX"}}
    monkeypatch.setattr(steps, "AdminPayoutsPage", lambda _: page)
    for name in ("sign_in_admin_app", "_admin", "expect", "_confirm"):
        monkeypatch.setattr(steps, name, MagicMock())

    steps.record_return(MagicMock(), plp)

    page.find_by_code.assert_called_once_with("AGRX", "E2E X")
    page.find_row.assert_not_called()


def test_an_audit_event_that_arrives_late_is_counted(monkeypatch):
    one = {"metadata": {"outcome": steps.APPROVED}}
    reads = iter([[one], [one, one]])
    monkeypatch.setattr(steps.aud, "events_for", lambda *a, **kw: next(reads))
    monkeypatch.setattr(steps.time, "sleep", lambda _: None)

    with pytest.raises(AssertionError):
        steps._decisions(MagicMock(), {"id": "p1", "number": "0123456789"}, 1)
