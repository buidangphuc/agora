import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import type { StaffReturnRow } from "@/lib/gateway/orders";

import { ReturnQueueView } from "./ReturnQueueView";
import { parseReturnFilters } from "./domain/orderFilters";

vi.mock("./actions", () => ({ decideReturnAction: vi.fn() }));

afterEach(cleanup);

const row = (orderId: string, paidOnline: boolean): StaffReturnRow => ({
  id: `r-${orderId}`,
  orderId,
  buyerId: "b-1",
  sellerId: "s-1",
  reason: "Hàng lỗi",
  refundAmount: 10000,
  status: ReturnStatus.APPROVED,
  createdAt: "2026-12-25T00:00:00.000Z",
  paidOnline,
  valued: false,
});

const buttons = (orderId: string) =>
  within(screen.getByRole("row", { name: new RegExp(orderId) }))
    .getAllByRole("button")
    .map((b) => b.textContent);

describe("ReturnQueueView", () => {
  it("offers the ending that fits the payment", () => {
    render(
      <ReturnQueueView
        rows={[row("online", true), row("cash", false)]}
        nextCursor=""
        filters={parseReturnFilters({ status: "approved" })}
        canDecide
        linkOrder={false}
      />,
    );
    expect(buttons("online")).toEqual(["Từ chối", "Đã hoàn tiền"]);
    expect(buttons("cash")).toEqual(["Từ chối", "Đã hoàn ngoài hệ thống"]);
    expect(screen.queryByRole("link", { name: "online" })).toBeNull();
  });

  it("does not offer to reject a valued return", () => {
    render(
      <ReturnQueueView
        rows={[{ ...row("valued", false), valued: true }]}
        nextCursor=""
        filters={parseReturnFilters({ status: "approved" })}
        canDecide
        linkOrder={false}
      />,
    );
    expect(buttons("valued")).toEqual(["Đã hoàn ngoài hệ thống"]);
  });
});
