import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { CampaignView } from "@/lib/gateway/campaigns";

import { CampaignTable } from "./CampaignRow";
import { cancelCampaignAction, updateCampaignAction } from "./actions";

vi.mock("./actions", () => ({
  cancelCampaignAction: vi.fn(),
  updateCampaignAction: vi.fn(),
  createCampaignAction: vi.fn(),
}));

const base: CampaignView = {
  id: "fs-1",
  listingId: "l-1",
  variantId: "",
  salePrice: 99000,
  stockCap: 50,
  perBuyerLimit: 0,
  stockSold: 7,
  startsAt: "2099-11-01T01:00:00.000Z",
  endsAt: "2099-11-01T05:00:00.000Z",
  status: "scheduled",
  cancelledAt: "",
};

const withStatus = (status: CampaignView["status"]): CampaignView => ({
  ...base,
  status,
  cancelledAt: status === "cancelled" ? "2026-11-01T00:00:00.000Z" : "",
});

function renderRow(campaign: CampaignView) {
  return render(<CampaignTable canEdit campaigns={[campaign]} />);
}

const statusOf = () =>
  screen.getByTestId("campaign-status").getAttribute("data-status");

beforeEach(() => vi.clearAllMocks());

describe("CampaignRow", () => {
  it("edit only when scheduled: enabled on a scheduled row", () => {
    renderRow(withStatus("scheduled"));
    const edit = screen.getByTestId("campaign-edit");
    expect(edit).toBeInTheDocument();
    expect(edit).not.toBeDisabled();
    expect(edit).not.toHaveAttribute("aria-disabled", "true");
  });

  it.each(["active", "ended", "cancelled"] as const)(
    "edit only when scheduled: absent or disabled on a %s row",
    (status) => {
      renderRow(withStatus(status));
      const edit = screen.queryByTestId("campaign-edit");
      if (edit) {
        const disabled =
          (edit as HTMLButtonElement).disabled ||
          edit.getAttribute("aria-disabled") === "true";
        expect(disabled).toBe(true);
      }
    },
  );

  it("keeps the purchase limit when another field is edited", async () => {
    vi.mocked(updateCampaignAction).mockResolvedValue({
      ok: true,
      campaign: base,
    });
    renderRow({ ...base, perBuyerLimit: 2 });
    fireEvent.click(screen.getByTestId("campaign-edit"));
    fireEvent.change(screen.getByLabelText(/Số lượng tối đa/), {
      target: { value: "40" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    await waitFor(() =>
      expect(updateCampaignAction).toHaveBeenCalledWith(
        "fs-1",
        expect.objectContaining({ stockCap: "40", perBuyerLimit: "2" }),
      ),
    );
  });

  it("shows the derived status of the row", () => {
    renderRow(withStatus("ended"));
    expect(screen.getByTestId("campaign-row")).toBeInTheDocument();
    expect(statusOf()).toBe("ended");
  });

  it("offers cancel only for scheduled or active rows", () => {
    const { unmount } = renderRow(withStatus("active"));
    expect(screen.getByTestId("campaign-cancel")).toBeInTheDocument();
    unmount();
    renderRow(withStatus("ended"));
    expect(screen.queryByTestId("campaign-cancel")).toBeNull();
  });

  it("filter and cancel from the list: cancel needs confirmation and the row then shows cancelled", async () => {
    vi.mocked(cancelCampaignAction).mockResolvedValue({
      ok: true,
      campaign: withStatus("cancelled"),
    });
    renderRow(withStatus("active"));
    fireEvent.click(screen.getByTestId("campaign-cancel"));
    expect(cancelCampaignAction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("campaign-cancel-confirm"));
    await waitFor(() => expect(statusOf()).toBe("cancelled"));
    expect(cancelCampaignAction).toHaveBeenCalledTimes(1);
    expect(cancelCampaignAction).toHaveBeenCalledWith("fs-1");
    expect(screen.queryByTestId("campaign-cancel")).toBeNull();
  });

  it("filter and cancel from the list: a refused cancel keeps the status and shows the error", async () => {
    vi.mocked(cancelCampaignAction).mockResolvedValue({
      ok: false,
      error: "Hệ thống kiểm toán đang tạm ngưng.",
    });
    renderRow(withStatus("active"));
    fireEvent.click(screen.getByTestId("campaign-cancel"));
    fireEvent.click(screen.getByTestId("campaign-cancel-confirm"));
    await waitFor(() =>
      expect(
        screen.getByText("Hệ thống kiểm toán đang tạm ngưng."),
      ).toBeInTheDocument(),
    );
    expect(statusOf()).toBe("active");
  });
});

describe("CampaignTable rows read again", () => {
  it("shows the server row after an edit made on an earlier read", async () => {
    vi.mocked(updateCampaignAction).mockResolvedValue({
      ok: true,
      campaign: { ...base, stockSold: 0 },
    });
    const view = renderRow({ ...base, stockSold: 0 });
    fireEvent.click(screen.getByTestId("campaign-edit"));
    fireEvent.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    await waitFor(() => expect(updateCampaignAction).toHaveBeenCalled());
    view.rerender(<CampaignTable canEdit campaigns={[]} />);
    view.rerender(
      <CampaignTable canEdit campaigns={[{ ...base, status: "active" }]} />,
    );
    expect(statusOf()).toBe("active");
    expect(screen.getByText("7 / 50")).toBeInTheDocument();
  });
});
