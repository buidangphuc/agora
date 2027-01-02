import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { CampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { cancelCampaignAction } from "../actions";
import { FlashSaleTab } from "./FlashSaleTab";
import { campaignRow } from "./testRows";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
  usePathname: () => "/seller/marketing",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("../actions", () => ({
  createCampaignAction: vi.fn(),
  cancelCampaignAction: vi.fn(),
  searchMyListingsAction: vi.fn().mockResolvedValue({ ok: false, error: "x" }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(cancelCampaignAction).mockResolvedValue({ ok: true });
});
afterEach(() => vi.unstubAllEnvs());

const rowFor = (text: string) =>
  screen.getByText(text).closest('[data-testid="campaign-row"]') as HTMLElement;

describe("FlashSaleTab", () => {
  it("Campaigns are listed with status and sold over cap: title, status and sold/cap per row", () => {
    render(
      <FlashSaleTab
        titles={{ "lst-1": "Áo thun", "lst-2": "Giày" }}
        rows={[
          campaignRow({ id: "c1", listingId: "lst-1", stockCap: 10 }),
          campaignRow({
            id: "c2",
            listingId: "lst-2",
            status: CampaignStatus.ACTIVE,
            stockCap: 20,
            stockSold: 5,
          }),
        ]}
      />,
    );
    expect(within(rowFor("Áo thun")).getByText("Sắp chạy")).toBeInTheDocument();
    expect(within(rowFor("Áo thun")).getByText("0/10")).toBeInTheDocument();
    expect(within(rowFor("Giày")).getByText("Đang chạy")).toBeInTheDocument();
    expect(within(rowFor("Giày")).getByText("5/20")).toBeInTheDocument();
  });

  it("keeps the row with the listing id when the title lookup fails", () => {
    render(
      <FlashSaleTab
        titles={{}}
        rows={[campaignRow({ id: "c1", listingId: "lst-unknown" })]}
      />,
    );
    expect(screen.getAllByTestId("campaign-row")).toHaveLength(1);
    expect(within(rowFor("lst-unknown")).getByText("0/10")).toBeInTheDocument();
  });

  it("Cancelling a scheduled campaign: confirming calls the action with only the campaign id", async () => {
    render(
      <FlashSaleTab
        titles={{ "lst-1": "Áo thun" }}
        rows={[campaignRow({ id: "c7", listingId: "lst-1" })]}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(cancelCampaignAction).not.toHaveBeenCalled();
    fireEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Hủy flash sale",
      }),
    );
    await vi.waitFor(() =>
      expect(cancelCampaignAction).toHaveBeenCalledTimes(1),
    );
    expect(cancelCampaignAction).toHaveBeenCalledWith("c7");
  });

  it("Cancelling the confirmation changes nothing: Hủy on a campaign calls nothing", async () => {
    render(
      <FlashSaleTab
        titles={{ "lst-1": "Áo thun" }}
        rows={[campaignRow({ id: "c7", listingId: "lst-1" })]}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    fireEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Hủy",
      }),
    );
    expect(cancelCampaignAction).not.toHaveBeenCalled();
  });

  it("Cancelling a scheduled campaign: a server refusal (already started) is shown", async () => {
    vi.mocked(cancelCampaignAction).mockResolvedValue({
      ok: false,
      error: "Flash sale đã bắt đầu, không thể hủy",
    });
    render(<FlashSaleTab titles={{}} rows={[campaignRow({ id: "c7" })]} />);
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    fireEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Hủy flash sale",
      }),
    );
    expect(
      await screen.findByText("Flash sale đã bắt đầu, không thể hủy"),
    ).toBeInTheDocument();
  });

  it("Active and ended campaigns offer no cancel control: ACTIVE, ENDED, CANCELLED rows have no Hủy", () => {
    render(
      <FlashSaleTab
        titles={{}}
        rows={[
          campaignRow({
            id: "a",
            listingId: "la",
            status: CampaignStatus.ACTIVE,
          }),
          campaignRow({
            id: "e",
            listingId: "le",
            status: CampaignStatus.ENDED,
          }),
          campaignRow({
            id: "x",
            listingId: "lx",
            status: CampaignStatus.CANCELLED,
          }),
        ]}
      />,
    );
    expect(screen.getAllByTestId("campaign-row")).toHaveLength(3);
    expect(screen.queryByRole("button", { name: "Hủy" })).toBeNull();
  });

  it("Empty list shows an empty state: Tạo flash sale call to action and no alert", () => {
    render(<FlashSaleTab titles={{}} rows={[]} />);
    expect(screen.queryAllByTestId("campaign-row")).toHaveLength(0);
    expect(screen.getAllByText("Tạo flash sale").length).toBeGreaterThan(0);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows the start and end with the hour in Vietnam time", () => {
    vi.stubEnv("TZ", "America/Los_Angeles");
    render(
      <FlashSaleTab
        titles={{}}
        rows={[
          campaignRow({
            startsAt: "2026-11-01T01:00:00Z",
            endsAt: "2026-11-01T17:30:00Z",
          }),
        ]}
      />,
    );
    const row = screen.getByTestId("campaign-row");
    expect(row).toHaveTextContent("08:00:00 1/11/2026");
    expect(row).toHaveTextContent("00:30:00 2/11/2026");
  });

  it("375 px layout: the row list scrolls or stacks instead of overflowing the viewport", () => {
    render(<FlashSaleTab titles={{}} rows={[campaignRow()]} />);
    expect(screen.getByTestId("marketing-list").className).toMatch(
      /overflow-x-auto|flex-col|grid-cols-1|space-y/,
    );
  });
});
