import { violations } from "@fe-platform/ui/testing/axe";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { AdCampaignForm } from "./AdCampaignForm";
import { BundleManager } from "./BundleManager";
import {
  createAdCampaignAction,
  createBundleAction,
  searchMyListingsAction,
} from "./actions";

vi.mock("./actions", () => ({
  createAdCampaignAction: vi.fn(),
  createBundleAction: vi.fn(),
  searchMyListingsAction: vi.fn(),
}));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

const listings = [
  { id: "l1", title: "Áo" },
  { id: "l2", title: "Quần" },
];

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(searchMyListingsAction).mockResolvedValue({
    ok: true,
    data: { page: { items: listings, nextCursor: "", total: listings.length } },
  } as never);
});

const pick = async (title: string) =>
  fireEvent.click(await screen.findByLabelText(title));

describe("BundleManager", () => {
  const bundles = [
    {
      id: "b1",
      sellerId: "s",
      title: "Combo hè",
      listingIds: ["l1", "l2"],
      bundlePrice: 300000,
      createdAt: "01/10/2026",
    },
  ];

  it("lists existing bundles in a Table", () => {
    render(<BundleManager bundles={bundles} />);
    const table = screen.getByRole("table", { name: "Combo hiện có" });
    expect(within(table).getByText("Combo hè")).toBeInTheDocument();
  });

  it("shows the field error and an error toast, and sends nothing when fewer than 2 are picked", async () => {
    render(<BundleManager bundles={[]} />);
    fireEvent.change(screen.getByLabelText(/Tên combo/), {
      target: { value: "X" },
    });
    fireEvent.change(screen.getByLabelText(/Giá combo/), {
      target: { value: "100" },
    });
    await pick("Áo");
    fireEvent.click(screen.getByRole("button", { name: "Tạo combo" }));
    expect(
      screen.getByText("Chọn ít nhất 2 sản phẩm cho combo."),
    ).toBeInTheDocument();
    expect(toastError).toHaveBeenCalledWith(
      "Chọn ít nhất 2 sản phẩm cho combo.",
    );
    expect(createBundleAction).not.toHaveBeenCalled();
  });

  it("creates a bundle: pending, success toast, form reset", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(createBundleAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    render(<BundleManager bundles={[]} />);
    fireEvent.change(screen.getByLabelText(/Tên combo/), {
      target: { value: "X" },
    });
    fireEvent.change(screen.getByLabelText(/Giá combo/), {
      target: { value: "100" },
    });
    await pick("Áo");
    await pick("Quần");
    fireEvent.click(screen.getByRole("button", { name: "Tạo combo" }));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Tạo combo" })).toBeDisabled(),
    );
    expect(createBundleAction).toHaveBeenCalledWith("X", ["l1", "l2"], 100);
    resolve({ ok: true, data: { bundle: bundles[0] } });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã tạo combo"),
    );
    expect(screen.getByLabelText(/Tên combo/)).toHaveValue("");
    expect(screen.getByLabelText("Áo")).not.toBeChecked();
  });

  it("shows the server error in an Alert and a toast", async () => {
    vi.mocked(createBundleAction).mockResolvedValue({
      ok: false,
      error: "Trùng tên",
    });
    render(<BundleManager bundles={[]} />);
    fireEvent.change(screen.getByLabelText(/Tên combo/), {
      target: { value: "X" },
    });
    fireEvent.change(screen.getByLabelText(/Giá combo/), {
      target: { value: "100" },
    });
    await pick("Áo");
    await pick("Quần");
    fireEvent.click(screen.getByRole("button", { name: "Tạo combo" }));
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Trùng tên"),
    );
    expect(toastError).toHaveBeenCalledWith("Trùng tên");
  });
});

describe("whole dong amounts", () => {
  const type = (label: RegExp, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } });

  it("names a fraction in the combo price and sends nothing", async () => {
    render(<BundleManager bundles={[]} />);
    type(/Tên combo/, "X");
    type(/Giá combo/, "100.5");
    await pick("Áo");
    await pick("Quần");
    fireEvent.click(screen.getByRole("button", { name: "Tạo combo" }));
    expect(screen.getByLabelText(/Giá combo/)).toHaveAccessibleDescription(
      "Giá combo phải là số nguyên.",
    );
    expect(createBundleAction).not.toHaveBeenCalled();
  });

  it("names a fraction in the ad budget and in the bid and sends nothing", async () => {
    render(<AdCampaignForm />);
    await pick("Áo");
    type(/Ngân sách/, "5000.5");
    type(/Giá thầu/, "500.5");
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    expect(screen.getByLabelText(/Ngân sách/)).toHaveAccessibleDescription(
      "Ngân sách phải là số nguyên.",
    );
    expect(screen.getByLabelText(/Giá thầu/)).toHaveAccessibleDescription(
      "Giá thầu phải là số nguyên.",
    );
    expect(createAdCampaignAction).not.toHaveBeenCalled();
  });
});

describe("AdCampaignForm", () => {
  it("validates budget and bid inline", () => {
    render(<AdCampaignForm />);
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    expect(screen.getByText("Ngân sách phải lớn hơn 0.")).toBeInTheDocument();
    expect(screen.getByText("Giá thầu phải lớn hơn 0.")).toBeInTheDocument();
    expect(createAdCampaignAction).not.toHaveBeenCalled();
  });

  it("rejects bid below 500 (Bid below minimum is rejected)", () => {
    render(<AdCampaignForm />);
    fireEvent.change(screen.getByLabelText(/Ngân sách/), {
      target: { value: "5000" },
    });
    fireEvent.change(screen.getByLabelText(/Giá thầu/), {
      target: { value: "499" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    expect(screen.getByText("Giá thầu tối thiểu là ₫500.")).toBeInTheDocument();
    expect(createAdCampaignAction).not.toHaveBeenCalled();
  });

  it("rejects budget below bid (Ad form: budget below the bid is rejected)", () => {
    render(<AdCampaignForm />);
    fireEvent.change(screen.getByLabelText(/Ngân sách/), {
      target: { value: "800" },
    });
    fireEvent.change(screen.getByLabelText(/Giá thầu/), {
      target: { value: "1000" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    expect(
      screen.getByText("Ngân sách phải lớn hơn hoặc bằng giá thầu."),
    ).toBeInTheDocument();
    expect(createAdCampaignAction).not.toHaveBeenCalled();
  });

  it("accepts bid of exactly 500 and keeps no client-only list (Bid of exactly 500 is accepted)", async () => {
    vi.mocked(createAdCampaignAction).mockResolvedValue({
      ok: true,
      data: {
        campaign: {
          id: "campaign-12345",
          budget: 5000,
          bid: 500,
          statusText: "Đang chạy",
        } as never,
      },
    });
    render(<AdCampaignForm />);
    await pick("Áo");
    fireEvent.change(screen.getByLabelText(/Ngân sách/), {
      target: { value: "5000" },
    });
    fireEvent.change(screen.getByLabelText(/Giá thầu/), {
      target: { value: "500" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã tạo chiến dịch quảng cáo"),
    );
    expect(createAdCampaignAction).toHaveBeenCalledWith("l1", 5000, 500);
    expect(screen.queryByText("Chiến dịch vừa tạo")).not.toBeInTheDocument();
    expect(screen.queryByText("#campaign")).not.toBeInTheDocument();
    expect(screen.getByLabelText(/Ngân sách/)).toHaveValue(null);
  });

  it("surfaces a server failure", async () => {
    vi.mocked(createAdCampaignAction).mockResolvedValue({
      ok: false,
      error: "Hết ngân sách",
    });
    render(<AdCampaignForm />);
    await pick("Áo");
    fireEvent.change(screen.getByLabelText(/Ngân sách/), {
      target: { value: "5000" },
    });
    fireEvent.change(screen.getByLabelText(/Giá thầu/), {
      target: { value: "500" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Hết ngân sách"),
    );
    expect(toastError).toHaveBeenCalledWith("Hết ngân sách");
  });
});

describe("combo and ad form accessibility", () => {
  it("a refused combo has no axe violations", async () => {
    render(<BundleManager bundles={[]} />);
    await screen.findByLabelText("Áo");
    fireEvent.click(screen.getByRole("button", { name: "Tạo combo" }));
    expect(await violations(document.body)).toEqual([]);
  });

  it("a refused ad campaign has no axe violations", async () => {
    render(<AdCampaignForm />);
    await screen.findByLabelText("Áo");
    fireEvent.click(screen.getByRole("button", { name: "Chạy quảng cáo" }));
    expect(await violations(document.body)).toEqual([]);
  });
});
