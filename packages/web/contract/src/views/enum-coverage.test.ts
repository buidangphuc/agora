import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  Dispute,
  DisputeStatus,
  Report,
  ReportStatus,
} from "../generated/platform/engagement/v1/engagement_pb";
import {
  Listing,
  ListingStatus,
} from "../generated/platform/listing/v1/listing_pb";
import {
  Order,
  OrderReturn,
  OrderStatus,
  ReturnStatus,
  Shipment,
  ShipmentStatus,
} from "../generated/platform/order/v1/order_pb";
import {
  PaymentStatus,
  PaymentTransaction,
} from "../generated/platform/payment/v1/payment_pb";
import { mapDispute } from "./disputes";
import { labelOf } from "./labels";
import { mapListing } from "./listings";
import { mapOrder, mapReturn, mapShipment } from "./orders";
import { mapTransaction } from "./payment";
import { mapReport } from "./reports";

interface Screen {
  type: EnumType;
  show: (status: number) => string;
  texts: Record<string, string>;
}

const screens: Record<string, Screen> = {
  order: {
    type: proto3.getEnumType(OrderStatus),
    show: (status) =>
      labelOf(
        "orderStatus",
        OrderStatus[mapOrder(new Order({ status })).status],
      ),
    texts: {
      PENDING: "Chờ xử lý",
      PAID: "Đã thanh toán",
      SHIPPED: "Đang giao hàng",
      COMPLETED: "Đã hoàn thành",
      CANCELLED: "Đã hủy",
    },
  },
  shipment: {
    type: proto3.getEnumType(ShipmentStatus),
    show: (status) => mapShipment(new Shipment({ status })).statusText,
    texts: {
      PENDING: "Chờ lấy hàng",
      PICKED_UP: "Đã lấy hàng",
      IN_TRANSIT: "Đang vận chuyển",
      DELIVERED: "Đã giao hàng",
      FAILED: "Giao hàng thất bại",
    },
  },
  return: {
    type: proto3.getEnumType(ReturnStatus),
    show: (status) =>
      labelOf(
        "returnStatus",
        ReturnStatus[mapReturn(new OrderReturn({ status })).status],
      ),
    texts: {
      PENDING: "Chờ duyệt",
      APPROVED: "Đã duyệt",
      REJECTED: "Đã từ chối",
      REFUND_DECIDED: "Đã chấp nhận hoàn tiền",
      CLOSED: "Đã đóng",
    },
  },
  payment: {
    type: proto3.getEnumType(PaymentStatus),
    show: (status) =>
      labelOf(
        "paymentStatus",
        PaymentStatus[
          mapTransaction(new PaymentTransaction({ status })).status
        ],
      ),
    texts: {
      PENDING: "Chờ thanh toán",
      PAID: "Đã thanh toán",
      FAILED: "Thanh toán thất bại",
      PARTIALLY_REFUNDED: "Đã chấp nhận hoàn một phần",
      REFUNDED: "Đã chấp nhận hoàn toàn bộ",
      CANCELLED: "Đã hủy",
    },
  },
  dispute: {
    type: proto3.getEnumType(DisputeStatus),
    show: (status) =>
      labelOf("disputeStatus", mapDispute(new Dispute({ status })).status),
    texts: {
      OPEN: "Đang chờ xử lý",
      INVESTIGATING: "Đang điều tra",
      RESOLVED: "Đã giải quyết",
      REJECTED: "Đã từ chối",
    },
  },
  report: {
    type: proto3.getEnumType(ReportStatus),
    show: (status) => mapReport(new Report({ status })).status,
    texts: { OPEN: "open", ACTIONED: "actioned", DISMISSED: "dismissed" },
  },
  listing: {
    type: proto3.getEnumType(ListingStatus),
    show: (status) => mapListing(new Listing({ status }), (key) => key).status,
    texts: {
      DRAFT: "draft",
      PUBLISHED: "published",
      REJECTED: "rejected",
      PENDING_REVIEW: "pending_review",
      BANNED: "banned",
      HELD: "held",
      DELETED: "deleted",
    },
  },
};

describe.each(Object.entries(screens))("%s status", (_name, screen) => {
  it("has its own text for every value of the contract", () => {
    const shown = screen.type.values
      .filter((v) => v.no !== 0)
      .map((v) => [v.localName, screen.show(v.no)]);
    expect(Object.fromEntries(shown)).toEqual(screen.texts);
    expect(new Set(shown.map(([, text]) => text)).size).toBe(shown.length);
  });
});

it.each(["order", "shipment", "return", "payment", "dispute", "report"])(
  "%s: a status that this build does not know is not shown as a normal one",
  (name) => {
    const { show, texts } = screens[name];
    expect(Object.values(texts)).not.toContain(show(99));
    expect(show(99)).toBe(show(0));
  },
);
