"""Flash-sale seeding and meters for the advertised-price scenarios (change order-advertised-price).

Reuses `flash_hold_support` for the campaign seed and the stock meter; this module adds what a
purchase flow needs on top:

  * `create_campaign`   a campaign on a listing, seeded as the listing-owning seller (an admin
                        CreateCampaign is audited first and fails closed without audit)
  * `cancel_campaign`   an admin cancels the running sale (CancelMyCampaign refuses a started one).
                        The Flipt kill-switch is shared state across scenarios, so it is not flipped here.
  * `flash_remaining`   GetFlashSaleStock.remaining (cap - sold - live holds)
  * `flash_sold`        the campaign's stock_sold, read by its seller through ListMyCampaigns
"""

from __future__ import annotations

from tests.e2e.support import flash_hold_support as fh


def create_campaign(
    seller_token: str,
    listing_id: str,
    sale_price: int,
    stock_cap: int,
    variant_id: str = "",
) -> str:
    """CreateCampaign as the owning seller; returns the campaign id."""
    assert not variant_id, "variant campaigns are not used by the end-to-end scenarios"
    return fh.seed_flash_campaign(seller_token, listing_id, stock_cap, sale_price)


def cancel_campaign(admin_token: str, campaign_id: str) -> None:
    resp = fh._post(admin_token, fh.GATEWAY_FLASH + "CancelCampaign", {"campaignId": campaign_id})
    assert resp.status_code == 200, f"CancelCampaign {resp.status_code}: {resp.text}"


def flash_remaining(campaign_id: str) -> int:
    return fh.stock(campaign_id)["remaining"]


def flash_sold(seller_token: str, campaign_id: str) -> int:
    """The committed units of the campaign; a hold counts only once committed."""
    body = {"page": {"pageSize": 100}}
    resp = fh._post(seller_token, fh.GATEWAY_FLASH + "ListMyCampaigns", body)
    assert resp.status_code == 200, f"ListMyCampaigns {resp.status_code}: {resp.text}"
    for campaign in resp.json().get("campaigns", []):
        if campaign.get("id") == campaign_id:
            return int(campaign.get("stockSold") or 0)
    raise AssertionError(f"campaign {campaign_id} is not listed for its seller: {resp.text[:300]}")
