import { render, screen, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { AdCampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { AdCampaignTable } from "./AdCampaignTable";

vi.mock("./actions", () => ({
  pauseAdCampaignAction: vi.fn(),
  resumeAdCampaignAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

it("shows every money column and counter", () => {
  render(
    <AdCampaignTable
      campaigns={[
        {
          id: "c1",
          sellerId: "s1",
          listingId: "l1",
          listingTitle: "Áo thun",
          budget: 50000,
          bid: 1000,
          spent: 2000,
          impressions: 3,
          clicks: 1,
          unbilledClicks: 7,
          status: AdCampaignStatus.ACTIVE,
          createdAt: "",
        },
      ]}
    />,
  );
  const table = within(screen.getByRole("table"));
  const headers = table
    .getAllByRole("columnheader")
    .map((h) => h.textContent ?? "");
  const cells = table
    .getAllByRole("cell")
    .map(
      (c) =>
        (c.querySelector(":scope > span.md\\:hidden + span") ?? c)
          .textContent ?? "",
    );
  const cell = (title: string) => cells[headers.indexOf(title)];
  expect(cell("Sản phẩm")).toBe("Áo thun");
  expect(cell("Ngân sách còn lại")).toBe("48.000đ");
  expect(cell("Giá thầu")).toBe("1.000đ");
  expect(cell("Đã chi")).toBe("2.000đ");
  expect(cell("Lượt hiển thị")).toBe("3");
  expect(cell("Lượt nhấp tính phí")).toBe("1");
  expect(cell("Lượt nhấp miễn phí")).toBe("7");
  expect(cell("Trạng thái")).toBe("Đang chạy");
});
