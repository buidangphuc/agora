import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";

import { type FormVariant, ListingForm } from "./ListingForm";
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

const PRICE_MESSAGE = "Giá phân loại tối đa là 1.000.000.000.000đ.";
const STOCK_MESSAGE =
  "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647.";
const DELTA_MESSAGE = "Tồn kho sau điều chỉnh tối đa là 2.147.483.647.";

const named = (text: string) => [
  { group: "color" as const, value: "", customText: text },
];

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(saveListingAction).mockResolvedValue({ ok: false, message: "x" });
});

function renderForm(variants: FormVariant[], listingId?: string) {
  render(
    <ListingForm
      listingId={listingId}
      categories={[{ id: "cat1", name: "Điện thoại" }]}
      submitLabel="Lưu"
      defaults={{
        title: "Phone",
        categoryId: "cat1",
        price: 1000,
        stock: 3,
        variants,
      }}
    />,
  );
}

const type = (field: HTMLElement, value: string) =>
  fireEvent.change(field, { target: { value } });
const submit = () =>
  fireEvent.submit(
    screen
      .getByRole("button", { name: "Lưu" })
      .closest("form") as HTMLFormElement,
  );

it.each([
  [
    "Giá (đ)",
    "1000000000001",
    "1000000000000",
    `${PRICE_MESSAGE} 1.000.000.000.001đ`,
  ],
  ["Kho", "2147483648", "2147483647", STOCK_MESSAGE],
])(
  "names a variant over the maximum at %s and sends the maximum",
  async (label, over, highest, message) => {
    renderForm([{ options: named("Đỏ") }, { options: named("Xanh") }]);
    const [red, blue] = screen.getAllByLabelText(label);
    type(blue, over);
    submit();
    expect(blue).toHaveAccessibleDescription(message);
    expect(red).not.toHaveAttribute("aria-invalid");
    expect(saveListingAction).not.toHaveBeenCalled();

    type(blue, highest);
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
    expect(blue).not.toHaveAttribute("aria-invalid");
  },
);

it("names a stock change that takes a saved variant over the maximum", async () => {
  renderForm([{ id: "v1", options: named("Đỏ"), stock: 2147483646 }], "l1");
  const change = screen.getByLabelText("Điều chỉnh tồn kho (Đỏ)");
  type(change, "2");
  submit();
  expect(change).toHaveAccessibleDescription(DELTA_MESSAGE);
  expect(saveListingAction).not.toHaveBeenCalled();

  type(change, "1");
  submit();
  await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
  const sent = vi.mocked(saveListingAction).mock.calls[0][1];
  expect(JSON.parse(String(sent.get("variantStockDeltas")))).toEqual([
    { variantId: "v1", delta: 1 },
  ]);
});
