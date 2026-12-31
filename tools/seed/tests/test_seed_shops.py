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


def test_the_full_seed_approves_kyc_with_the_typed_decision(monkeypatch):
    module = seed_module()
    reviews = []

    class Kyc:
        dry_run = False

        def post(self, path, payload, token=None):
            method = path.rsplit("/", 1)[-1]
            if method == "CreateKycUploadUrl":
                return 200, {"uploadUrl": "http://objects.test/kyc/1", "docRef": "1"}
            if method == "SubmitKyc":
                return 200, {"id": "sub-1"}
            if method == "ReviewKyc":
                reviews.append(payload)
            return 200, {}

    monkeypatch.setattr(module, "requests", None)
    module.MarketplaceSeeder(Kyc()).verify_seller("seller", "token", "KYC_DOCUMENT_TYPE_NATIONAL_ID")
    assert reviews == [{"id": "sub-1", "reviewDecision": "KYC_DECISION_APPROVE"}]
