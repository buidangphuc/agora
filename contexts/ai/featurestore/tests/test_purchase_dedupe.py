import pytest
from conftest import AS_OF, h, write_inputs
from test_dataset import add_ecommerce_columns
from test_materialize import ev

from featurestore import inputs


@pytest.mark.parametrize(
    ("events", "kept"),
    [
        pytest.param(
            [ev("e1", "purchase", "u1", "L1", h(3)), ev("e2", "purchase", "u1", "L2", h(3))],
            {"e1", "e2"},
            id="two listings of one order both stay",
        ),
        pytest.param(
            [ev("e1", "purchase", "u1", "L1", h(3)), ev("e2", "purchase", "u2", "L1", h(2))],
            {"e1", "e2"},
            id="two buyers with the same transaction id both stay",
        ),
        pytest.param(
            [
                ev("e1", "begin_checkout", "u1", "L1", h(4)),
                ev("e2", "add_payment_info", "u1", "L1", h(3)),
                ev("e3", "purchase", "u1", "L1", h(2)),
            ],
            {"e1", "e2", "e3"},
            id="other event types of the transaction stay",
        ),
        pytest.param(
            [ev("e1", "purchase", "u1", "L1", h(1)), ev("e2", "purchase", "u1", "L1", h(2))],
            {"e2"},
            id="the earliest row stays",
        ),
        pytest.param(
            [ev("e2", "purchase", "u1", "L1", h(2)), ev("e1", "purchase", "u1", "L1", h(2))],
            {"e1"},
            id="at the same time the lowest event id stays",
        ),
    ],
)
def test_purchase_rows_merge_only_for_the_same_buyer_listing_and_transaction(dirs, events, kept):
    write_inputs(dirs[0], events)
    add_ecommerce_columns(dirs[0], events, tx={e["id"]: "o-1" for e in events})
    con = inputs.connect(dirs[0], AS_OF)
    try:
        assert {r[0] for r in con.execute("SELECT event_id FROM events").fetchall()} == kept
    finally:
        con.close()
