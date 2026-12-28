import importlib.util
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]


def seed_module():
    spec = importlib.util.spec_from_file_location("seed_full", ROOT / "tools/seed/seed_full_marketplace.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class Platform:
    dry_run = False

    def __init__(self, shop_answer):
        self.shop_answer = shop_answer
        self.shops = {}

    def post(self, path, payload, token=None):
        method = path.rsplit("/", 1)[-1]
        if method == "Login":
            return 200, {"token": f"token-{payload['identifier']}"}
        if method == "GetVerificationStatus":
            return 200, {"status": "VERIFICATION_STATUS_VERIFIED"}
        if method == "CreateShop":
            self.shops[token] = payload
            return self.shop_answer
        return 200, {}


def test_the_full_seed_opens_a_shop_for_each_seller():
    module = seed_module()
    platform = Platform((200, {"shop": {"shopId": "s1"}, "created": True}))
    module.MarketplaceSeeder(platform).seed_sellers()
    assert platform.shops == {
        f"token-{s['phone']}": {"name": s["shop_name"], "province": "PROVINCE_HA_NOI", "wardCode": "00008"}
        for s in module.SELLERS_DATA
    }


@pytest.mark.parametrize("answer", [(503, {"code": "unavailable"}), (200, {}), (0, "connection refused")])
def test_the_full_seed_stops_when_a_shop_cannot_be_opened(answer):
    module = seed_module()
    with pytest.raises(SystemExit, match="could not open a shop"):
        module.MarketplaceSeeder(Platform(answer)).seed_sellers()
