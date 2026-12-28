import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ShopProfileForm } from "./ShopProfileForm";
import { updateShopAction } from "./actions";

vi.mock("./actions", () => ({
  updateShopAction: vi.fn(),
  searchMyListingsAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/AddressUnitFields", () => ({
  AddressUnitFields: () => null,
}));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

const EMPTY = {
  shopId: "shop-1",
  version: 1,
  name: "",
  province: 1,
  wardCode: "00008",
  bannerUrl: "",
  tagline: "",
  featured: [] as string[],
  theme: "default" as "default" | "dark" | "festive",
};
const initial = (over: Partial<typeof EMPTY> = {}) => ({ ...EMPTY, ...over });
const FULL = initial({
  name: "Hoa Mai",
  bannerUrl: "https://cdn.test/b.png",
  tagline: "Hoa tươi mỗi ngày",
  featured: ["a", "b"],
  theme: "festive",
});
const saved = (over: Partial<typeof EMPTY> = {}) => {
  const { bannerUrl: _, ...state } = initial(over);
  return state;
};
const TITLES = { a: "Hoa hồng", b: "Hoa cúc" };
const tagline = () => screen.getByLabelText(/Tagline/);

const field = () => screen.getByLabelText(/Tên gian hàng/);
const save = () =>
  fireEvent.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

beforeEach(() => vi.clearAllMocks());

describe("ShopProfileForm", () => {
  it("is pre-filled with the current name (name field)", () => {
    render(
      <ShopProfileForm
        initial={initial({ name: "Cửa hàng Hoa Mai" })}
        titles={{}}
      />,
    );
    expect(field()).toHaveValue("Cửa hàng Hoa Mai");
  });

  it("saves a new name: pending, then a success toast", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(updateShopAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    render(<ShopProfileForm initial={initial()} titles={{}} />);
    fireEvent.change(field(), { target: { value: "Nhà Sách An Nhiên" } });
    save();
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Lưu thay đổi" }),
      ).toBeDisabled(),
    );
    expect(
      screen.getByRole("button", { name: "Lưu thay đổi" }),
    ).toHaveAttribute("aria-busy", "true");
    expect(updateShopAction).toHaveBeenCalledWith(
      expect.objectContaining({ name: "" }),
      expect.objectContaining({ name: "Nhà Sách An Nhiên" }),
    );
    resolve({ ok: true, saved: saved({ name: "Nhà Sách An Nhiên" }) });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã lưu thông tin gian hàng"),
    );
  });

  it("rejects a blank name inline and sends nothing", () => {
    render(
      <ShopProfileForm initial={initial({ name: "Cũ" })} titles={{}} />,
    );
    fireEvent.change(field(), { target: { value: "   " } });
    save();
    expect(field()).toHaveAttribute("aria-invalid", "true");
    const describedBy = field().getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(describedBy)).toHaveTextContent(
      "Nhập tên gian hàng.",
    );
    expect(updateShopAction).not.toHaveBeenCalled();
  });

  it("rejects a name longer than 80 characters", () => {
    render(<ShopProfileForm initial={initial()} titles={{}} />);
    fireEvent.change(field(), { target: { value: "x".repeat(81) } });
    save();
    expect(
      screen.getByText("Tên gian hàng tối đa 80 ký tự."),
    ).toBeInTheDocument();
    expect(updateShopAction).not.toHaveBeenCalled();
  });

  it("accepts exactly 80 characters", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({ ok: true, saved: saved() });
    render(<ShopProfileForm initial={initial()} titles={{}} />);
    fireEvent.change(field(), { target: { value: "x".repeat(80) } });
    save();
    await waitFor(() => expect(updateShopAction).toHaveBeenCalled());
  });

  it("shows a server error in an Alert and a toast", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({
      ok: false,
      error: "slug taken",
      saved: saved({ name: "A" }),
    });
    render(
      <ShopProfileForm initial={initial({ name: "A" })} titles={{}} />,
    );
    save();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("slug taken"),
    );
    expect(toastError).toHaveBeenCalledWith("slug taken");
  });

  it("is pre-filled with the current storefront", () => {
    render(<ShopProfileForm initial={FULL} titles={TITLES} />);
    expect(screen.getByAltText("Banner gian hàng")).toHaveAttribute(
      "src",
      "https://cdn.test/b.png",
    );
    expect(tagline()).toHaveValue("Hoa tươi mỗi ngày");
    const rose = screen.getByText("Hoa hồng");
    const daisy = screen.getByText("Hoa cúc");
    expect(
      rose.compareDocumentPosition(daisy) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByLabelText(/Giao diện/)).toHaveValue("festive");
  });

  it("saves the full storefront with the changed tagline", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({
      ok: true,
      saved: saved({ ...FULL, tagline: "Mới", version: 2 }),
    });
    render(<ShopProfileForm initial={FULL} titles={TITLES} />);
    fireEvent.change(tagline(), { target: { value: "Mới" } });
    save();
    await waitFor(() =>
      expect(updateShopAction).toHaveBeenCalledTimes(1),
    );
    const { bannerUrl: _, ...base } = FULL;
    expect(updateShopAction).toHaveBeenCalledWith(base, {
      ...base,
      tagline: "Mới",
    });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã lưu thông tin gian hàng"),
    );
  });

  it("rejects an invalid tagline inline and sends nothing", () => {
    render(<ShopProfileForm initial={FULL} titles={TITLES} />);
    fireEvent.change(tagline(), { target: { value: "x".repeat(121) } });
    save();
    expect(screen.getByText("Tagline tối đa 120 ký tự.")).toBeInTheDocument();
    expect(updateShopAction).not.toHaveBeenCalled();
  });

  it("server rejection keeps the input", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({
      ok: false,
      error: "Sản phẩm nổi bật không hợp lệ.",
      saved: saved(FULL),
    });
    render(<ShopProfileForm initial={FULL} titles={TITLES} />);
    fireEvent.change(tagline(), { target: { value: "Đang gõ dở" } });
    save();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Sản phẩm nổi bật không hợp lệ.",
      ),
    );
    expect(tagline()).toHaveValue("Đang gõ dở");
    expect(screen.getByText("Hoa hồng")).toBeInTheDocument();
    expect(screen.getByText("Hoa cúc")).toBeInTheDocument();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("saves again against the version of the last save", async () => {
    vi.mocked(updateShopAction).mockResolvedValue({
      ok: true,
      saved: saved({ ...FULL, version: 2 }),
    });
    render(<ShopProfileForm initial={FULL} titles={TITLES} />);
    save();
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledTimes(1));
    save();
    await waitFor(() => expect(updateShopAction).toHaveBeenCalledTimes(2));
    expect(vi.mocked(updateShopAction).mock.calls[1][0]).toMatchObject({
      version: 2,
    });
  });
});
