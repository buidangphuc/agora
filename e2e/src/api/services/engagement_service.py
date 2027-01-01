"""Favorites, Reviews, Q&A & Disputes service client."""

from __future__ import annotations

from typing import Any

from src.api.services.base_service import BaseService


class EngagementService(BaseService):
    def toggle_favorite(self, listing_id: str) -> dict[str, Any]:
        return self.post(
            "/platform.engagement.v1.EngagementService/AddFavorite",
            {"listingId": listing_id},
        )

    def remove_favorite(self, listing_id: str) -> dict[str, Any]:
        return self.post(
            "/platform.engagement.v1.EngagementService/RemoveFavorite",
            {"listingId": listing_id},
        )

    def list_favorites(self) -> dict[str, Any]:
        return self.post("/platform.engagement.v1.EngagementService/ListFavorites", {})

    def ask_question(self, listing_id: str, question_text: str) -> dict[str, Any]:
        return self.post(
            "/platform.engagement.v1.EngagementService/AskQuestion",
            {"listingId": listing_id, "questionText": question_text},
        )

    def add_review(
        self, listing_id: str, rating: int, comment: str = "", order_id: str = ""
    ) -> dict[str, Any]:
        return self.post(
            "/platform.engagement.v1.EngagementService/CreateReview",
            {
                "listingId": listing_id,
                "rating": rating,
                "comment": comment,
                "orderId": order_id,
            },
        )

    def get_rating_summary(self, listing_id: str) -> dict[str, Any]:
        return self.post(
            "/platform.engagement.v1.EngagementService/GetListingRatingSummary",
            {"listingId": listing_id},
        )
