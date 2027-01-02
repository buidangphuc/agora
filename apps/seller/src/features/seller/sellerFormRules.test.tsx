import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { AdCampaignForm } from "./AdCampaignForm";
import { BundleManager } from "./BundleManager";
import { FeaturedListingsPicker } from "./FeaturedListingsPicker";
import { QuickActions } from "./QuickActions";
import { ShopBannerField } from "./ShopBannerField";
import { ShopProfileForm } from "./ShopProfileForm";
import {
  createShopVoucherAction,
  getShopBannerUploadAction,
  searchMyListingsAction,
  updateShopAction,
} from "./actions";
import { FlashSaleForm } from "./marketing/FlashSaleForm";
import { ShopVoucherForm } from "./marketing/ShopVoucherForm";

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("./actions", () => ({
  createAdCampaignAction: vi.fn(),
  createBundleAction: vi.fn(),
  createCampaignAction: vi.fn(),
  createShopVoucherAction: vi.fn(),
  getShopBannerUploadAction: vi.fn(),
  searchMyListingsAction: vi.fn(),
  updateShopAction: vi.fn(),
}));
vi.mock("./ShopPlaceFields", () => ({ ShopPlaceFields: () => null }));

const shop = {
  shopId: "s1",
  version: 1,
  name: "Tiệm A",
  province: 79,
  wardCode: "1",
  tagline: "",
  theme: "default" as const,
  featured: [] as string[],
  bannerUrl: "",
};

const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const submit = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

function closingAsks() {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(searchMyListingsAction).mockResolvedValue({
    ok: true,
    data: { page: { items: [{ id: "a", title: "Áo" }] } },
  } as never);
});

describe("unsaved work", () => {
  it.each([
    [
      "shop profile",
      <ShopProfileForm key="s" initial={shop} titles={{}} />,
      /Tên gian hàng/,
    ],
    ["voucher", <ShopVoucherForm key="v" />, /Mã voucher/],
    ["flash sale", <FlashSaleForm key="f" />, /Giá flash sale/],
    ["ad", <AdCampaignForm key="a" />, /Ngân sách/],
    ["combo", <BundleManager key="b" bundles={[]} />, /Tên combo/],
  ])("asks before the %s form is left with work in it", (_, form, label) => {
    render(form);
    expect(closingAsks()).toBe(false);
    type(label, "9");
    expect(closingAsks()).toBe(true);
  });
});

describe("the first wrong field", () => {
  it.each([
    ["voucher", <ShopVoucherForm key="v" />, "Tạo voucher", /Mã voucher/],
    ["combo", <BundleManager key="b" bundles={[]} />, "Tạo combo", /Tên combo/],
    ["flash sale", <FlashSaleForm key="f" />, "Tạo flash sale", /Tìm sản phẩm/],
    ["ad", <AdCampaignForm key="a" />, "Chạy quảng cáo", /Tìm sản phẩm/],
  ])("of the %s form gets the focus", async (_, form, button, label) => {
    render(form);
    submit(button);
    await waitFor(() => expect(screen.getByLabelText(label)).toHaveFocus());
  });

  it("of the shop profile form gets the focus", async () => {
    render(<ShopProfileForm initial={shop} titles={{}} />);
    type(/Tên gian hàng/, " ");
    submit("Lưu thay đổi");
    await waitFor(() =>
      expect(screen.getByLabelText(/Tên gian hàng/)).toHaveFocus(),
    );
  });
});

describe("money and limits", () => {
  it.each([
    [<ShopVoucherForm key="v" />, /Chi tiêu tối thiểu/],
    [<ShopVoucherForm key="v2" />, /Giảm tối đa/],
    [<FlashSaleForm key="f" />, /Giá flash sale/],
    [<AdCampaignForm key="a" />, /Ngân sách/],
    [<AdCampaignForm key="a2" />, /Giá thầu/],
    [<BundleManager key="b" bundles={[]} />, /Giá combo/],
  ])("groups the digits of the money field %#", (form, label) => {
    render(form);
    type(label, "1500000");
    expect(screen.getByLabelText(label)).toHaveValue("1.500.000");
  });

  it("refuses a voucher code with another character and a part percent", () => {
    render(<ShopVoucherForm />);
    type(/Mã voucher/, "a b");
    type(/Giá trị giảm/, "10.5");
    submit("Tạo voucher");
    expect(
      screen.getByText("Mã gồm 3 đến 32 chữ cái không dấu hoặc chữ số"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Phần trăm phải là số nguyên từ 1 đến 100"),
    ).toBeInTheDocument();
    expect(createShopVoucherAction).not.toHaveBeenCalled();
  });

  it("refuses a combo name over its limit and counts it", () => {
    render(<BundleManager bundles={[]} />);
    type(/Tên combo/, "a".repeat(121));
    submit("Tạo combo");
    expect(screen.getByText("Tên combo tối đa 120 ký tự.")).toBeInTheDocument();
    expect(screen.getByText("121/120")).toBeInTheDocument();
  });

  it("counts the tagline", () => {
    render(<ShopProfileForm initial={shop} titles={{}} />);
    type(/Tagline/, "abc");
    expect(screen.getByText("3/120")).toBeInTheDocument();
  });

  it("takes the lowest bid from promotion", () => {
    render(
      <AdCampaignForm limits={{ minBid: 700, maxBid: 0, maxBudget: 0 }} />,
    );
    type(/Giá thầu/, "600");
    submit("Chạy quảng cáo");
    expect(screen.getByText("Giá thầu tối thiểu là 700đ.")).toBeInTheDocument();
  });
});

describe("featured products", () => {
  it("are held to the number of the plan", async () => {
    render(
      <FeaturedListingsPicker
        value={["x"]}
        titles={{ x: "Mũ" }}
        limit={1}
        onChange={vi.fn()}
      />,
    );
    expect(screen.getByText("Tối đa 1 sản phẩm nổi bật.")).toBeInTheDocument();
    expect(await screen.findByRole("checkbox", { name: "Áo" })).toBeDisabled();
  });

  it("have no cap in the form when the plan gives none", async () => {
    const onChange = vi.fn();
    render(
      <FeaturedListingsPicker
        value={["1", "2", "3", "4", "5", "6"]}
        titles={{}}
        limit={null}
        onChange={onChange}
      />,
    );
    fireEvent.click(await screen.findByRole("checkbox", { name: "Áo" }));
    expect(onChange).toHaveBeenCalledWith(["1", "2", "3", "4", "5", "6", "a"]);
  });
});

describe("messages", () => {
  it("shows a refused save once, where the seller decided", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({
      ok: false,
      error: "Tên đã bị dùng",
      saved: shop,
    } as never);
    render(<ShopProfileForm initial={shop} titles={{}} />);
    submit("Lưu thay đổi");
    expect(await screen.findByText("Tên đã bị dùng")).toBeInTheDocument();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("confirms a created voucher", async () => {
    vi.mocked(createShopVoucherAction).mockResolvedValue({ ok: true } as never);
    render(<ShopVoucherForm />);
    type(/Mã voucher/, "SALE10");
    type(/Giá trị giảm/, "10");
    type(/Số lượt dùng/, "5");
    type(/Bắt đầu/, "2027-02-01T00:00");
    type(/Kết thúc/, "2027-02-02T00:00");
    submit("Tạo voucher");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã tạo voucher"),
    );
  });

  it("never shows the text of a thrown upload error", async () => {
    vi.mocked(getShopBannerUploadAction).mockRejectedValue(
      new TypeError("Failed to fetch"),
    );
    render(<ShopBannerField shopId="s1" value="" onChange={vi.fn()} />);
    fireEvent.change(screen.getByLabelText("Banner gian hàng"), {
      target: {
        files: [new File(["x"], "a.png", { type: "image/png" })],
      },
    });
    expect(
      await screen.findByText("Tải tệp thất bại, vui lòng thử lại."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Failed to fetch")).toBeNull();
  });
});

describe("quick actions", () => {
  it("link to the product list", () => {
    render(<QuickActions />);
    expect(
      screen.getByRole("link", { name: "Tất cả sản phẩm" }),
    ).toHaveAttribute("href", "/seller/products");
  });
});
