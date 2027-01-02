import { DisputeReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it } from "vitest";
import { SellerDisputes } from "./SellerDisputes";

const dispute = {
  id: "d1",
  returnId: "r1",
  status: "RESOLVED" as const,
  ruling: "BUYER_FAVOUR" as const,
  reasonCode: DisputeReason.DAMAGED,
  reason: "Hộp bị móp",
  createdAt: "2026-12-20T03:00:00.000Z",
};

describe("SellerDisputes", () => {
  it("shows the state, the ruling and the reason of the buyer", async () => {
    const { container } = render(
      <SellerDisputes
        retryHref="/back"
        read={{ status: "ok", disputes: [dispute] }}
      />,
    );
    expect(screen.getByText("Đã giải quyết")).toBeInTheDocument();
    expect(container).toHaveTextContent("Phán quyết: Người mua thắng");
    expect(container).toHaveTextContent("Lý do của người mua: Hàng hư hỏng");
    expect(container).toHaveTextContent("Hộp bị móp");
    expect(container).toHaveTextContent("Mở lúc: 10:00:00 20/12/2026");
    expect(await violations(container)).toEqual([]);
  });

  it("names no ruling before there is one", () => {
    const { container } = render(
      <SellerDisputes
        retryHref="/back"
        read={{
          status: "ok",
          disputes: [{ ...dispute, status: "OPEN", ruling: "" }],
        }}
      />,
    );
    expect(container).not.toHaveTextContent("Phán quyết");
  });

  it("draws nothing for an order without a dispute", () => {
    const { container } = render(
      <SellerDisputes
        retryHref="/back"
        read={{ status: "ok", disputes: [] }}
      />,
    );
    expect(container).toBeEmptyDOMElement();
  });

  it("offers a retry after a failed read", () => {
    render(
      <SellerDisputes retryHref="/back" read={{ status: "unavailable" }} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được khiếu nại.",
    );
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/back",
    );
  });
});
