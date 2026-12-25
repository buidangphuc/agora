"""Listing service: create/list/delete listings + categories (used for API seeding)."""

from __future__ import annotations

from typing import Any

import httpx

from src.constants import gateway_endpoints as ep
from src.models import Listing

from .base_service import BaseService

# Frontend/proto status enum names (a bare "published" is ignored -> defaults DRAFT).
_STATUS_ENUM = {
    "published": "LISTING_STATUS_PUBLISHED",
    "draft": "LISTING_STATUS_DRAFT",
}


def variant_options(
    *, color: str = "", size: str = "", other_color: str = "", other_size: str = ""
) -> list[dict[str, str]]:
    """Options of a variant: slugs of contracts/variant-options/options.json, or free text ("Khác")."""
    chosen = [
        ("VARIANT_OPTION_GROUP_COLOR", "value", color),
        ("VARIANT_OPTION_GROUP_COLOR", "customText", other_color),
        ("VARIANT_OPTION_GROUP_SIZE", "value", size),
        ("VARIANT_OPTION_GROUP_SIZE", "customText", other_size),
    ]
    return [{"group": group, field: text} for group, field, text in chosen if text]


class ListingService(BaseService):
    def create_listing(self, listing: Listing, variants: list[dict[str, Any]] | None = None) -> str:
        """Create a listing (requires a seller bearer token). Returns listing id.

        `variants` (optional) are Variant dicts (`options` from `variant_options`, `sku`, `price`,
        `stock`, `imageUrl`); the server assigns their ids and derives their names.

        The RPC wraps the entity: request `{"listing": {...}}`, response
        `{"listing": {"id": ...}}`.
        """
        payload: dict[str, Any] = {
            "listing": {
                "title": listing.title,
                "categoryId": listing.category_id,
                "price": listing.price,
                "stock": listing.stock,
                "status": _STATUS_ENUM.get(listing.status, listing.status),
                "currency": listing.currency,
                "description": listing.description,
            }
        }
        if variants:
            payload["listing"]["variants"] = variants
        data = self.post(ep.LISTING_CREATE, payload)
        listing_id = (data.get("listing") or {}).get("id", "")
        listing.listing_id = listing_id
        return listing_id

    def get_listing(self, listing_id: str) -> dict[str, Any]:
        """Read a listing back (public scope); used to learn server-assigned variant ids."""
        data = self.post("/platform.listing.v1.ListingService/GetListing", {"id": listing_id})
        return data.get("listing") or {}

    def update_listing(self, listing_id: str, **changes: Any) -> dict[str, Any]:
        """UpdateListing echoing the read listing with `changes` applied (proto JSON field
        names, e.g. `price`). Stock never travels here: the server ignores `Listing.stock`
        on an update, so `stock=` raises; use `restock` or `set_stock`. Needs the owner's token."""
        if "stock" in changes:
            raise ValueError("update_listing cannot change stock; use restock() or set_stock()")
        current = self.get_listing(listing_id)
        current.update(changes)
        data = self.post("/platform.listing.v1.ListingService/UpdateListing", {"listing": current})
        return data.get("listing") or {}

    def restock(self, listing_id: str, delta: int) -> dict[str, Any]:
        """UpdateListing with an explicit signed `stockDelta` (owner token)."""
        current = self.get_listing(listing_id)
        data = self.post(
            "/platform.listing.v1.ListingService/UpdateListing",
            {"listing": current, "stockDelta": delta},
        )
        return data.get("listing") or {}

    def set_stock(self, listing_id: str, target: int) -> dict[str, Any]:
        """Bring the stored stock to `target` by sending the difference from the stock just read."""
        current = self.get_listing(listing_id)
        delta = target - int(current.get("stock", 0))
        data = self.post(
            "/platform.listing.v1.ListingService/UpdateListing",
            {"listing": current, "stockDelta": delta},
        )
        return data.get("listing") or {}

    def delete_listing(self, listing_id: str) -> dict[str, Any]:
        return self.post("/platform.listing.v1.ListingService/DeleteListing", {"id": listing_id})

    def image_upload_url_response(self, content_type: str, size_bytes: int) -> httpx.Response:
        """GetImageUploadUrl without raising on 4xx: the upload scenario asserts the refusal."""
        return self.send(
            "POST",
            ep.LISTING_IMAGE_UPLOAD_URL,
            json_body={"contentType": content_type, "sizeBytes": size_bytes},
        )

    def list_categories(self) -> list[dict]:
        data = self.post(ep.LISTING_CATEGORIES, {})
        result = data.get("result") or data
        return result.get("categories", [])

    # ── Storefront / shop display name ───────────────────────────────────
    def upsert_storefront(self, slug: str, display_name: str = "") -> dict[str, Any]:
        """Create/replace the calling seller's storefront (seller bearer token).

        The seller id is forced from the principal server-side.
        """
        data = self.post(
            ep.LISTING_UPSERT_STOREFRONT,
            {"storefront": {"slug": slug, "displayName": display_name}},
        )
        return data.get("storefront") or {}

    def get_storefront(self, seller_id: str) -> dict[str, Any]:
        data = self.post(ep.LISTING_GET_STOREFRONT, {"sellerId": seller_id})
        return data.get("storefront") or {}

    def upsert_full_storefront(self, storefront: dict[str, Any]) -> dict[str, Any]:
        """UpsertStorefront with a complete proto-JSON storefront body (seller token)."""
        data = self.post(ep.LISTING_UPSERT_STOREFRONT, {"storefront": storefront})
        return data.get("storefront") or {}

    def set_listing_status(self, listing_id: str, status: str) -> dict[str, Any]:
        return self.update_listing(listing_id, status=_STATUS_ENUM.get(status, status))
