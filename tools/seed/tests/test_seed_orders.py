import importlib.util
import json
import re
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
DELIVERED = "PARCEL_STATE_DELIVERED"
TYPED_CODE = re.compile(r"(?<![A-Za-z])[A-Z]{2,5}[-_]?(?:[A-Z]{2}[-_])?[0-9A-F]{6,}")
NEXT = {
    "PARCEL_STATE_CREATED": "PARCEL_STATE_PICKED_UP",
    "PARCEL_STATE_PICKED_UP": "PARCEL_STATE_OUT_FOR_DELIVERY",
    "PARCEL_STATE_OUT_FOR_DELIVERY": DELIVERED,
}


def seed_module():
    spec = importlib.util.spec_from_file_location("seed_full", ROOT / "tools/seed/seed_full_marketplace.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class Platform:
    dry_run = False
    base_url = "http://gateway.test"

    def __init__(self, refused="", refuses=None, sweeps=False):
        self.refused = refused
        self.refuses = refuses
        self.sweeps = sweeps
        self.calls = []
        self.orders = {}
        self.parcels = {}

    def post(self, path, payload, token=None):
        method = path.rsplit("/", 1)[-1]
        self.calls.append((method, payload))
        if method == self.refused and method != "MoveParcels":
            return 400, {"code": "failed_precondition"}
        if method == "Login":
            return 200, {"result": {"token": "staff"}}
        if method == "CreateOrder":
            if self.refuses and self.refuses(payload):
                return 400, {"code": "failed_precondition"}
            order_id = f"o{len(self.orders) + 1}"
            self.orders[order_id] = {"method": payload["payment_method"], "status": "ORDER_STATUS_PENDING"}
            return 200, {"orders": [{"id": order_id, "items": [{"listingId": "l1"}]}]}
        if method == "UpdateOrderStatus":
            self.orders[payload["id"]]["status"] = "ORDER_STATUS_SHIPPED"
            self.parcels[f"CC{payload['id']}"] = {"order": payload["id"], "state": "PARCEL_STATE_CREATED"}
        if method == "ListParcels":
            return 200, {"parcels": [self.parcel(f"CC{payload['search']}")]}
        if method == "MoveParcels":
            if method == self.refused:
                return 200, {"results": [{"refusal": "PARCEL_REFUSAL_STALE"} for _ in payload["moves"]]}
            for move in payload["moves"]:
                self.parcels[move["code"]]["state"] = move["toState"]
            return 200, {"results": [{"parcel": self.parcel(m["code"])} for m in payload["moves"]]}
        if method == "GetOrder":
            if self.sweeps and self.orders[payload["id"]]["method"] == 2:
                self.orders[payload["id"]]["status"] = "ORDER_STATUS_CANCELLED"
            return 200, {"order": {**self.orders[payload["id"]], "deliveredAt": "2027-01-01T00:00:00Z"}}
        if method == "ConfirmReceipt":
            self.orders[payload["id"]]["status"] = "ORDER_STATUS_COMPLETED"
        return 200, {}

    def parcel(self, code):
        state = self.parcels[code]["state"]
        return {
            "code": code,
            "direction": "PARCEL_DIRECTION_TO_BUYER",
            "state": state,
            "version": "1",
            "allowedMoves": [NEXT[state]] if state in NEXT else [],
        }

    def sent(self, method):
        return [payload for name, payload in self.calls if name == method]


def history(monkeypatch, platform, payment_method=1):
    module = seed_module()
    real = module.random.choice
    monkeypatch.setattr(module.random, "choice", lambda seq: payment_method if seq == [1, 2] else real(seq))
    monkeypatch.setattr(subprocess, "run", lambda *a, **k: subprocess.CompletedProcess(a, 0))
    seeder = module.MarketplaceSeeder(platform)
    seeder.seller_tokens = {"shop": "seller-token"}
    seeder.buyer_tokens = {"buyer": "buyer-token"}
    seeder.created_listings = [{"id": "l1", "seller_user": "shop", "seller_id": "s1", "price": 1000, "variants": []}]
    seeder.seed_order_history_and_reviews(days=0)
    return seeder


def test_the_full_seed_completes_orders_through_the_parcel(monkeypatch):
    platform = Platform()
    seeder = history(monkeypatch, platform)
    assert {p["status"] for p in platform.sent("UpdateOrderStatus")} == {3}
    assert platform.sent("MoveParcels")
    assert {o["status"] for o in platform.orders.values()} == {"ORDER_STATUS_COMPLETED"}
    assert {row["status"] for row in seeder.created_orders} == {"ORDER_STATUS_COMPLETED"}
    assert len(platform.sent("CreateReview")) == 1


def test_the_full_seed_sends_no_tracking_code(monkeypatch):
    platform = Platform()
    history(monkeypatch, platform)
    sent = json.dumps([payload for _, payload in platform.calls])
    assert not TYPED_CODE.search(sent)
    assert "tracking_number" not in sent


@pytest.mark.parametrize("refused", ["UpdateOrderStatus", "MoveParcels", "CreateReview"])
def test_the_full_seed_stops_when_an_order_is_refused(monkeypatch, refused):
    with pytest.raises(SystemExit, match="o1"):
        history(monkeypatch, Platform(refused))


def test_the_full_seed_leaves_an_unpaid_online_order_alone(monkeypatch):
    platform = Platform()
    seeder = history(monkeypatch, platform, payment_method=2)
    unpaid = {order_id for order_id, order in platform.orders.items() if order["method"] == 2}
    assert unpaid
    assert not unpaid & {p["id"] for p in platform.sent("UpdateOrderStatus")}
    assert {row["status"] for row in seeder.created_orders} == {"ORDER_STATUS_PENDING"}


def test_the_full_seed_stops_when_a_review_order_is_not_placed(monkeypatch):
    with pytest.raises(SystemExit, match="CreateOrder HTTP 400 .*failed_precondition"):
        history(monkeypatch, Platform("CreateOrder"))


def test_the_full_seed_stops_when_no_history_checkout_is_placed(monkeypatch):
    with pytest.raises(SystemExit, match="CreateOrder HTTP 400 .*failed_precondition"):
        history(monkeypatch, Platform(refuses=lambda payload: "voucher_code" in payload))


def test_the_full_seed_counts_the_refused_checkouts(monkeypatch, capsys):
    asked = []

    def every_second(payload):
        if "voucher_code" not in payload:
            return False
        asked.append(payload)
        return len(asked) % 2 == 0

    seeder = history(monkeypatch, Platform(refuses=every_second))
    assert seeder.refused_checkouts == len(asked) // 2 > 0
    out = capsys.readouterr().out
    assert f"refused checkouts: {seeder.refused_checkouts}." in out
    assert "Added 1 verified reviews" in out


def test_the_full_seed_exports_the_status_an_unpaid_order_has_now(monkeypatch):
    seeder = history(monkeypatch, Platform(sweeps=True), payment_method=2)
    assert {row["status"] for row in seeder.created_orders} == {"ORDER_STATUS_CANCELLED"}
