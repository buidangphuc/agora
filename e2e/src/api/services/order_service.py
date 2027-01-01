"""Order service: cart checkout, purchase saga, RMA & shipment tracking."""

from __future__ import annotations

import uuid
from typing import Any

from src.api.services.base_service import BaseService
from src.constants import gateway_endpoints as ep


class OrderService(BaseService):
    def create_order(self, payload: dict | None = None) -> dict[str, Any]:
        """Create an order from cart items. Default payload uses COD with default address."""
        body = payload if payload is not None else {"paymentMethod": "PAYMENT_METHOD_COD"}
        return self.post(ep.ORDER_CREATE, body)

    def get_order(self, order_id: str) -> dict[str, Any]:
        return self.post(ep.ORDER_GET, {"id": order_id})

    def list_buyer_orders(self) -> dict[str, Any]:
        """The authenticated buyer's orders (response key ``orders``)."""
        return self.post(ep.ORDER_LIST_BUYER, {})

    def update_order_status(self, order_id: str, status: str) -> dict[str, Any]:
        """Drive an order to a status (e.g. ORDER_STATUS_SHIPPED); only the order's seller (or an admin) may, PENDING|PAID -> SHIPPED."""
        return self.post(ep.ORDER_UPDATE_STATUS, {"id": order_id, "status": status})

    def cancel_order(self, order_id: str, reason: str = "") -> dict[str, Any]:
        return self.post(ep.ORDER_CANCEL, {"id": order_id, "reason": reason})

    def get_saga_state(self, order_id: str) -> dict[str, Any]:
        return self.post(ep.ORDER_SAGA_STATE, {"orderId": order_id})

    def force_fail_saga(self, order_id: str) -> dict[str, Any]:
        """Trigger the compensating-transaction path (ReleaseStock, refund)."""
        return self.post(ep.ORDER_FORCE_FAIL_SAGA, {"orderId": order_id, "failStep": "payment"})

    def create_return_request(
        self, order_id: str, reason: str, refund_amount: int
    ) -> dict[str, Any]:
        return self.post(
            ep.ORDER_RETURN_CREATE,
            {
                "orderId": order_id,
                "reason": reason,
                "kind": "RETURN_KIND_REFUND_ONLY",
                "reasonCode": "RETURN_REASON_DAMAGED",
                "refundAmount": refund_amount,
                "requestKey": uuid.uuid4().hex,
            },
        )

    def get_return_request(self, return_id: str) -> dict[str, Any]:
        """The ``returnRequest`` object (buyer or seller of the order may read it)."""
        return self.post(ep.ORDER_RETURN_GET, {"id": return_id}).get("returnRequest", {})

    def decide_return(
        self, return_id: str, decision: str, reject_reason: str | None = None
    ) -> dict[str, Any]:
        body = {"returnId": return_id, "decision": decision}
        if decision == "RETURN_DECISION_REJECT":
            body["rejectReason"] = reject_reason or "RETURN_REJECT_REASON_OTHER"
        return self.post(ep.ORDER_RETURN_DECIDE, body)
