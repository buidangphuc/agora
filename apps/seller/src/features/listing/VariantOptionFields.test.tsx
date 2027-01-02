import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { type ListingDefaults, ListingForm } from "./ListingForm";
import { saveListingAction } from "./actions";

vi.mock("./actions", () => ({
  saveListingAction: vi.fn(),
  magicListingAction: vi.fn(),
  getUploadUrlAction: vi.fn(),
}));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const red = { group: "color" as const, value: "do", customText: "" };
const large = { group: "size" as const, value: "l", customText: "" };

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(saveListingAction).mockResolvedValue({ ok: false, message: "x" });
});

function renderForm(defaults: ListingDefaults = {}, listingId?: string) {
  render(
    <ListingForm
      listingId={listingId}
      categories={[
        { id: "cat-fashion", name: "Thời trang" },
        { id: "cat-electronics", name: "Điện tử" },
      ]}
      submitLabel="Lưu"
      defaults={{
        title: "Áo",
        categoryId: "cat-fashion",
        price: 1000,
        stock: 3,
        ...defaults,
      }}
    />,
  );
}

const pick = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const pickCategory = (value: string) =>
  fireEvent.change(screen.getByLabelText(/^Ngành hàng/), {
    target: { value },
  });
const add = () =>
  fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
const submit = () =>
  fireEvent.submit(
    screen
      .getByRole("button", { name: "Lưu" })
      .closest("form") as HTMLFormElement,
  );
const sent = () =>
  JSON.parse(
    String(
      (vi.mocked(saveListingAction).mock.calls[0][1] as FormData).get(
        "variants",
      ),
    ),
  );
const choices = (label: string) =>
  [...(screen.getByLabelText(label) as HTMLSelectElement).options].map(
    (o) => o.text,
  );

describe("options of a variant", () => {
  it("sends the picked colour and size and offers only the values of the category", async () => {
    renderForm();
    add();
    expect(screen.queryByLabelText("Tên phân loại")).not.toBeInTheDocument();
    expect(choices("Màu sắc")).toEqual(
      expect.arrayContaining(["Không có", "Hồng", "Xám", "Khác"]),
    );
    expect(choices("Kích cỡ")).toContain("Cỡ áo quần: L");
    pick("Kích cỡ", "l");
    pick("Màu sắc", "do");
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
    expect(sent()).toEqual([{ options: [red, large] }]);

    pickCategory("cat-electronics");
    expect(choices("Kích cỡ")).toContain("Dung lượng lưu trữ: 256GB");
    expect(choices("Kích cỡ")).not.toContain("Cỡ áo quần: L");
    expect(choices("Màu sắc")).toContain("Titan tự nhiên");
  });

  it("asks for the text of Khác and sends no request without it", async () => {
    renderForm({ categoryId: "cat-electronics" });
    add();
    pick("Kích cỡ", ":other");
    const text = screen.getByLabelText("Kích cỡ khác");
    expect(text).toHaveAccessibleDescription(
      "Người mua không lọc được theo nội dung này.",
    );
    submit();
    expect(screen.getByLabelText("Kích cỡ khác")).toHaveAccessibleDescription(
      expect.stringContaining("Nhập nội dung cho mục Khác."),
    );
    expect(saveListingAction).not.toHaveBeenCalled();

    fireEvent.change(text, { target: { value: "đ".repeat(51) } });
    submit();
    expect(text).toBeInvalid();
    expect(saveListingAction).not.toHaveBeenCalled();

    fireEvent.change(text, { target: { value: "256GB" } });
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
    expect(sent()).toEqual([
      { options: [{ group: "size", value: "", customText: "256GB" }] },
    ]);
  });

  it("clears a value that the new category does not have", () => {
    renderForm({
      variants: [
        { id: "v1", options: [red, large], stock: 1 },
        { id: "v2", options: [large], stock: 1 },
      ],
    });
    pickCategory("cat-electronics");
    const [firstColor] = screen.getAllByLabelText("Màu sắc");
    const sizes = screen.getAllByLabelText("Kích cỡ");
    expect(firstColor).toHaveValue("do");
    expect(sizes[0]).toHaveValue("");
    submit();
    expect(saveListingAction).not.toHaveBeenCalled();
    expect(
      screen.getAllByText("Chọn màu sắc hoặc kích cỡ cho phân loại."),
    ).toHaveLength(1);
  });

  it("does not drop a new row whose value the new category does not have", () => {
    renderForm();
    add();
    pick("Kích cỡ", "l");
    pickCategory("cat-electronics");
    submit();
    expect(saveListingAction).not.toHaveBeenCalled();
    expect(
      screen.getByText("Chọn màu sắc hoặc kích cỡ cho phân loại."),
    ).toBeInTheDocument();
  });

  it("asks a saved variant without options for them instead of removing it", () => {
    renderForm({ variants: [{ id: "v1", name: "Cũ", stock: 1 }] }, "l1");
    submit();
    expect(saveListingAction).not.toHaveBeenCalled();
    expect(
      screen.getByText("Chọn màu sắc hoặc kích cỡ cho phân loại."),
    ).toBeInTheDocument();
  });
});
