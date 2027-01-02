import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ListingForm } from "./ListingForm";
import { saveListingAction } from "./actions";

vi.mock("./actions", () => ({
  saveListingAction: vi.fn(),
  magicListingAction: vi.fn(),
  getUploadUrlAction: vi.fn(),
}));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
const toastSuccess = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: vi.fn() }),
}));

const categories = [{ id: "cat1", name: "Điện thoại" }];
const brands = [
  { code: "NO_BRAND", name: "Không có thương hiệu" },
  { code: "SONY", name: "Sony" },
];
const countries = [
  { code: "VN", name: "Việt Nam" },
  { code: "JP", name: "Nhật Bản" },
];
const valid = { title: "Phone", categoryId: "cat1", price: 1000, stock: 3 };

function renderForm(
  props: Partial<React.ComponentProps<typeof ListingForm>> = {},
) {
  return render(
    <ListingForm
      categories={categories}
      brands={brands}
      countries={countries}
      submitLabel="Lưu"
      {...props}
    />,
  );
}

const submit = () =>
  fireEvent.submit(
    screen
      .getByRole("button", { name: "Lưu" })
      .closest("form") as HTMLFormElement,
  );

const set = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

const sent = () => vi.mocked(saveListingAction).mock.calls[0][1] as FormData;

function closeTab() {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(saveListingAction).mockResolvedValue({
    ok: true,
    message: "ok",
    id: "l1",
  });
});

describe("ListingForm attributes", () => {
  it("sends the picked brand, origin and weight", async () => {
    renderForm({ defaults: valid });
    set("Thương hiệu", "SONY");
    set("Xuất xứ", "JP");
    set(/Khối lượng/, "250");
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalled());
    expect(sent().get("brandCode")).toBe("SONY");
    expect(sent().get("brandOther")).toBe("");
    expect(sent().get("originCountry")).toBe("JP");
    expect(sent().get("weightGrams")).toBe("250");
  });

  it("sends a brand that is not in the list as text", async () => {
    renderForm({ defaults: valid });
    set("Thương hiệu", "__other");
    set("Tên thương hiệu", "Xưởng A");
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalled());
    expect(sent().get("brandCode")).toBe("");
    expect(sent().get("brandOther")).toBe("Xưởng A");
  });

  it("sends the saved attributes of an edited listing unchanged", async () => {
    renderForm({
      listingId: "l1",
      brands: [],
      countries: [],
      defaults: {
        ...valid,
        brandCode: "SONY",
        originCountry: "VN",
        weightGrams: 500,
      },
    });
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalled());
    expect(sent().get("brandCode")).toBe("SONY");
    expect(sent().get("originCountry")).toBe("VN");
    expect(sent().get("weightGrams")).toBe("500");
  });

  it.each(["0", "1.5", "1000001"])(
    "names the weight %s and sends nothing",
    (weight) => {
      renderForm({ defaults: valid });
      set(/Khối lượng/, weight);
      submit();
      expect(screen.getByLabelText(/Khối lượng/)).toHaveAccessibleDescription(
        "Khối lượng phải là số nguyên từ 1 đến 1.000.000 gram.",
      );
      expect(saveListingAction).not.toHaveBeenCalled();
    },
  );
});

describe("ListingForm limits and counters", () => {
  it("counts the title and names one over 200 characters", () => {
    renderForm({ defaults: valid });
    const title = screen.getByLabelText(/Tên sản phẩm/);
    expect(title).toHaveAccessibleDescription("5/200");
    set(/Tên sản phẩm/, "a".repeat(201));
    submit();
    expect(title).toHaveAccessibleDescription(
      "Tiêu đề tối đa 200 ký tự. 201/200",
    );
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it("counts the description and the typed brand and bounds the SKU", () => {
    renderForm({
      defaults: {
        ...valid,
        description: "abc",
        brandOther: "May",
        variants: [{ options: [] }],
      },
    });
    expect(screen.getByLabelText("Mô tả chi tiết")).toHaveAccessibleDescription(
      "3/5000",
    );
    expect(
      screen.getByLabelText("Tên thương hiệu"),
    ).toHaveAccessibleDescription("3/50");
    expect(screen.getByLabelText("SKU")).toHaveAttribute("maxlength", "64");
  });
});

describe("ListingForm money", () => {
  it("groups the price and the variant price and sends plain numbers", async () => {
    renderForm({
      defaults: { ...valid, variants: [{ id: "v", options: [] }] },
    });
    set(/Giá bán/, "29990000");
    set("Giá (đ)", "1500000");
    expect(screen.getByLabelText(/Giá bán/)).toHaveValue("29.990.000");
    expect(screen.getByLabelText("Giá (đ)")).toHaveValue("1.500.000");
    expect(
      document.querySelector<HTMLInputElement>('input[name="price"]')?.value,
    ).toBe("29990000");
  });
});

describe("ListingForm focus on the first wrong field", () => {
  it("moves the focus to the first wrong field of a failed submit", () => {
    renderForm({ defaults: { title: "Phone", stock: 3 } });
    submit();
    expect(screen.getByLabelText(/Ngành hàng/)).toHaveFocus();
  });

  it("moves the focus to the field the server refused", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Giá không hợp lệ.",
      fieldErrors: { price: "Giá không hợp lệ." },
    });
    renderForm({ defaults: valid });
    submit();
    await waitFor(() => expect(screen.getByLabelText(/Giá bán/)).toHaveFocus());
  });
});

describe("ListingForm unsaved work", () => {
  it("warns only after a change and is quiet after the save", async () => {
    renderForm({ listingId: "l1", defaults: valid });
    expect(closeTab()).toBe(false);
    set(/Tên sản phẩm/, "Phone 2");
    expect(closeTab()).toBe(true);
    submit();
    await waitFor(() => expect(closeTab()).toBe(false));
  });

  it("asks before Hủy drops a change", () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderForm({ defaults: valid });
    set("Xuất xứ", "JP");
    expect(fireEvent.click(screen.getByRole("link", { name: "Hủy" }))).toBe(
      false,
    );
    expect(confirm).toHaveBeenCalled();
    confirm.mockRestore();
  });

  it("keeps warning when the save fails", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Lỗi",
    });
    renderForm({ listingId: "l1", defaults: valid });
    set(/Tên sản phẩm/, "Phone 2");
    submit();
    await screen.findByText("Lỗi");
    expect(closeTab()).toBe(true);
  });
});

describe("ListingForm row without options", () => {
  const unsent = "Chưa chọn tùy chọn nên phân loại này sẽ không được lưu.";
  const addRow = () =>
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));

  it("is marked before the save once it holds input", () => {
    renderForm({ defaults: valid });
    addRow();
    expect(screen.queryByText(unsent)).toBeNull();
    set("SKU", "A1");
    expect(screen.getByText(unsent)).toBeInTheDocument();
    set("Màu sắc", ":other");
    expect(screen.queryByText(unsent)).toBeNull();
  });

  it("does not make the form ask after the listing is created", async () => {
    renderForm({ defaults: valid });
    addRow();
    set("SKU", "A1");
    expect(closeTab()).toBe(true);
    submit();
    await screen.findByText("Đã đăng bán sản phẩm");
    expect(closeTab()).toBe(false);
  });
});

const pendingText = "Tin đăng đã được gửi và đang chờ kiểm duyệt.";

const refuse = (extra: Record<string, unknown> = {}) =>
  vi.mocked(saveListingAction).mockResolvedValue({
    ok: false,
    message: "Bị từ chối",
    error: "Bị từ chối",
    ...extra,
  });

describe("ListingForm answers of a save", () => {
  it("explains an edit that ends pending, once", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: pendingText,
      id: "l1",
      inReview: true,
    });
    renderForm({ listingId: "l1", defaults: valid });
    submit();
    expect(await screen.findByText(pendingText)).toBeInTheDocument();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("moves the focus to the refusal that names no field", async () => {
    refuse();
    renderForm({ defaults: valid });
    submit();
    const alert = await screen.findByRole("alert");
    await waitFor(() => expect(alert.parentElement).toHaveFocus());
  });

  it("shows a save that never answered", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(saveListingAction).mockRejectedValue(new Error("fetch failed"));
    renderForm({ defaults: valid });
    submit();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Có lỗi xảy ra.");
    await waitFor(() => expect(alert.parentElement).toHaveFocus());
  });

  it("puts a taken SKU on its variant", async () => {
    refuse({ fieldErrors: { variantSku: "Trùng SKU" }, sku: "B2" });
    const option = [{ group: "color" as const, value: "", customText: "Đỏ" }];
    renderForm({
      defaults: {
        ...valid,
        variants: [
          { options: option, sku: "A1" },
          { options: option, sku: "B2" },
        ],
      },
    });
    submit();
    const [first, second] = screen.getAllByLabelText("SKU");
    await waitFor(() => expect(second).toHaveFocus());
    expect(second).toHaveAccessibleDescription("Trùng SKU");
    expect(first).not.toHaveAttribute("aria-invalid");
  });

  it("puts a refused brand on the brand choice", async () => {
    refuse({ fieldErrors: { brandCode: "Chọn lại thương hiệu" } });
    renderForm({ defaults: { ...valid, brandCode: "SONY" } });
    submit();
    await waitFor(() =>
      expect(screen.getByLabelText("Thương hiệu")).toHaveFocus(),
    );
  });

  it("names an SKU with another character and sends nothing", () => {
    renderForm({ defaults: valid });
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    set("Màu sắc", ":other");
    set("Màu sắc khác", "Đỏ");
    set("SKU", "ÁO 01");
    submit();
    expect(screen.getByLabelText("SKU")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it("requires the name of another brand", () => {
    renderForm({ defaults: { ...valid, brandCode: "SONY" } });
    set("Thương hiệu", "__other");
    submit();
    expect(screen.getByLabelText("Tên thương hiệu")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it.each(["1e", "1.000"])("does not empty or shrink the weight %s", (w) => {
    renderForm({ defaults: { ...valid, weightGrams: 500 } });
    set(/Khối lượng/, w);
    expect(screen.getByLabelText(/Khối lượng/)).toHaveValue(w);
    submit();
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it("keeps asking while an unsent row holds typed values", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: "ok",
      id: "l1",
      variants: [],
    });
    renderForm({ listingId: "l1", defaults: valid });
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    set("SKU", "A1");
    submit();
    await waitFor(() => expect(toastSuccess).toHaveBeenCalled());
    expect(closeTab()).toBe(true);
  });
});
