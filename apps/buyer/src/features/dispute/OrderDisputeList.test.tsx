import { act, render, screen, within } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";

import type { ViewDispute } from "@/lib/gateway/disputes";
import { OrderDisputeList } from "./OrderDisputeList";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

// Contract under test (implementer creates OrderDisputeList.tsx):
//   <OrderDisputeList disputes={ViewDispute[]} failed?={boolean} />
//   section heading "Khiếu nại"; one data-testid="dispute-item" per dispute in
//   the given order, showing the status, the ruling (when set), resolution and
//   reason as plain text; empty => nothing is drawn;
//   failed => "Không tải được danh sách khiếu nại." and no items.

const base: ViewDispute = {
  id: "d1",
  orderId: "o1",
  claimantId: "b1",
  defendantId: "s1",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  awardedValue: 0,
  awardLimit: 0,
  awardFixed: false,
  createdAt: "2026-10-22T00:00:00.000Z",
};

describe("OrderDisputeList", () => {
  it("[Disputes are listed with status and ruling] lists disputes with status and ruling in server order", () => {
    render(
      <OrderDisputeList
        disputes={[
          {
            ...base,
            id: "d2",
            status: "RESOLVED",
            ruling: "BUYER_FAVOUR",
            resolution: "Hoàn tiền",
          },
          {
            ...base,
            id: "d1",
            status: "REJECTED",
          },
        ]}
      />,
    );
    const items = screen.getAllByTestId("dispute-item");
    expect(items).toHaveLength(2);
    expect(within(items[0]).getByText("Đã giải quyết")).toBeInTheDocument();
    expect(
      within(items[0]).getByText("Agora đồng ý với bạn"),
    ).toBeInTheDocument();
    expect(within(items[0]).getByText("Hoàn tiền")).toBeInTheDocument();
    expect(within(items[1]).getByText("Đã từ chối")).toBeInTheDocument();
    expect(within(items[1]).queryByText("Agora đồng ý với bạn")).toBeNull();
    expect(
      within(items[1]).queryByText("Agora đồng ý với người bán"),
    ).toBeNull();
  });

  it("[Order has no disputes] draws nothing without a dispute", () => {
    const { container } = render(<OrderDisputeList disputes={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("[Dispute list failure leaves the order page intact] shows only the error text when the load failed", () => {
    render(<OrderDisputeList disputes={[]} failed />);
    expect(
      screen.getByText("Không tải được danh sách khiếu nại."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Chưa có khiếu nại")).toBeNull();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    expect(screen.queryAllByTestId("dispute-item")).toHaveLength(0);
  });

  it("[Markup in a dispute is shown as text] renders dispute text as text", () => {
    const markup = "<img src=x onerror=alert(1)>";
    const { container } = render(
      <OrderDisputeList
        disputes={[{ ...base, reason: markup, resolution: markup }]}
      />,
    );
    expect(screen.getAllByText(markup).length).toBeGreaterThan(0);
    expect(container.querySelector("img")).toBeNull();
  });

  it("words a ruling for the seller to the buyer", () => {
    render(
      <OrderDisputeList
        disputes={[{ ...base, status: "RESOLVED", ruling: "SELLER_FAVOUR" }]}
      />,
    );
    expect(screen.getByText("Khiếu nại của bạn")).toBeInTheDocument();
    expect(screen.getByText("Agora đồng ý với người bán")).toBeInTheDocument();
    expect(screen.queryByText("Người bán thắng")).toBeNull();
  });

  it("says nothing about money", () => {
    const won = {
      ...base,
      status: "RESOLVED" as const,
      ruling: "BUYER_FAVOUR" as const,
    };
    render(<OrderDisputeList disputes={[won, { ...won, id: "d2" }]} />);
    const text = screen.getByRole("region", { name: "Khiếu nại" }).textContent;
    expect(text).not.toMatch(/xu|tiền|COD/);
  });

  it("shows the reason of the code and the pictures of the evidence", () => {
    render(
      <OrderDisputeList
        disputes={[
          {
            ...base,
            reason: "",
            reasonCode: "DAMAGED",
            evidenceLinks: ["https://s.test/e?sig=1"],
          },
        ]}
      />,
    );
    expect(screen.getByText("Lý do: Hàng hư hỏng")).toBeInTheDocument();
    const picture = screen.getByRole("img", { name: "Ảnh bằng chứng 1" });
    expect(picture).toHaveAttribute("src", "https://s.test/e?sig=1");
    expect(picture.closest("a")).toHaveAttribute(
      "href",
      "https://s.test/e?sig=1",
    );
  });
});

it("removes a picture of the evidence when its link has ended", () => {
  vi.useFakeTimers();
  render(
    <OrderDisputeList
      disputes={[
        { ...base, evidenceLinks: ["https://s.test/e?X-Amz-Expires=300"] },
      ]}
    />,
  );
  expect(
    screen.getByRole("img", { name: "Ảnh bằng chứng 1" }),
  ).toBeInTheDocument();
  act(() => vi.advanceTimersByTime(300_000));
  expect(screen.queryByRole("img", { name: "Ảnh bằng chứng 1" })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Ảnh đã hết hạn xem. Tải lại" }),
  ).toBeInTheDocument();
  vi.useRealTimers();
});
