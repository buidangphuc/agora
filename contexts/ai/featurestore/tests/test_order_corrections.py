from conftest import AS_OF, d, h, write_inputs

from featurestore import inputs, job, registry


def _view(user, at):
    return {"id": f"e-{user}", "type": "view", "user": user, "listing": "L1", "at": at}


def _order(row_id, order_id, status="PAID"):
    return {
        "id": row_id,
        "order": order_id,
        "buyer": "u1",
        "listing": "L1",
        "at": d(2),
        "status": status,
    }


def test_correction_rows_leave_the_features_unchanged(dirs, settings, redis):
    views = registry.load_registry(settings.registry_dir)
    events = [_view("u1", h(1))]
    sales = [_order("p1", "A"), _order("p2", "B")]
    corrections = [_order("c1", "A", "CANCELLED"), _order("r1", "B", "REFUNDED")]

    write_inputs(dirs[0], events, [], sales)
    before = job.materialize(settings, views, redis)["_rows"]
    write_inputs(dirs[0], events, [], sales + corrections)
    after = job.materialize(settings, views, redis)["_rows"]

    assert after == before
    assert before["user_activity@v3"][0]["paid_orders_30d"] == 2
    con = inputs.connect(dirs[0], AS_OF)
    assert con.execute("SELECT event_id FROM orders ORDER BY event_id").fetchall() == [
        ("p1",),
        ("p2",),
    ]
