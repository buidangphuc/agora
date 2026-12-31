from enum import StrEnum


class Language(StrEnum):
    VI = "vi"


class TextKey(StrEnum):
    SEARCH_UNAVAILABLE = "search_unavailable"
    ASSISTANT_NO_PRODUCT = "assistant_no_product"
    ASSISTANT_PRODUCTS = "assistant_products"
    ASSISTANT_RATING = "assistant_rating"
    SAFE_PRICE = "safe_price"
    SAFE_STOCK = "safe_stock"
    SAFE_RETURNS = "safe_returns"
    SAFE_COD = "safe_cod"
    ASPECT_QUALITY = "aspect_quality"
    ASPECT_DELIVERY = "aspect_delivery"
    ASPECT_PRICE = "aspect_price"
    ASPECT_SERVICE = "aspect_service"
    ASPECT_DESIGN = "aspect_design"
    ASPECT_AS_DESCRIBED = "aspect_as_described"
    REVIEWS_NONE = "reviews_none"
    REVIEWS_SOME_PRAISE = "reviews_some_praise"
    REVIEWS_SOME_COMPLAINT = "reviews_some_complaint"
    REVIEWS_UNRATED = "reviews_unrated"
    REVIEWS_POSITIVE = "reviews_positive"
    REVIEWS_NEGATIVE = "reviews_negative"
    REVIEWS_MIXED = "reviews_mixed"
    REVIEWS_NEUTRAL = "reviews_neutral"
    REVIEWS_SUMMARY = "reviews_summary"
    REVIEWS_TOP_PRAISE = "reviews_top_praise"
    REVIEWS_TOP_COMPLAINT = "reviews_top_complaint"


class ReplyKey(StrEnum):
    COPILOT_SHIPPING = "copilot_shipping"
    COPILOT_PRICE = "copilot_price"
    COPILOT_QUALITY = "copilot_quality"
    COPILOT_SIZE = "copilot_size"
    COPILOT_GENERAL = "copilot_general"
    COPILOT_STOCK_UNKNOWN = "copilot_stock_unknown"
    COPILOT_STOCK_SOLD_OUT = "copilot_stock_sold_out"
    COPILOT_STOCK_AVAILABLE = "copilot_stock_available"
    FOLLOWUPS_FASHION = "followups_fashion"
    FOLLOWUPS_TECH = "followups_tech"
    FOLLOWUPS_COSMETICS = "followups_cosmetics"
    FOLLOWUPS_GENERAL = "followups_general"
