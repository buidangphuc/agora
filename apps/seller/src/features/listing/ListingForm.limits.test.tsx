import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";

import { ListingForm } from "./ListingForm";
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

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(saveListingAction).mockResolvedValue({ ok: false, message: "x" });
});

it.each([
  [
    "listing price",
    undefined,
    /Giá bán/,
    "1000000000001",
    "1000000000000",
    "Giá tối đa là 1.000.000.000.000đ. 1.000.000.000.001đ",
  ],
  [
    "initial stock",
    undefined,
    /Kho hàng/,
    "2147483648",
    "2147483647",
    "Tồn kho tối đa là 2.147.483.647.",
  ],
  [
    "stock change",
    "l1",
    /Điều chỉnh tồn kho$/,
    "2147483645",
    "2147483644",
    "Tồn kho sau điều chỉnh tối đa là 2.147.483.647.",
  ],
])(
  "names the %s over the maximum and sends the maximum",
  async (_name, listingId, label, over, highest, message) => {
    render(
      <ListingForm
        listingId={listingId}
        categories={[{ id: "cat1", name: "Điện thoại" }]}
        submitLabel="Lưu"
        defaults={{ title: "Phone", categoryId: "cat1", price: 1000, stock: 3 }}
      />,
    );
    const field = screen.getByLabelText(label);
    const submit = (value: string) => {
      fireEvent.change(field, { target: { value } });
      fireEvent.submit(field.closest("form") as HTMLFormElement);
    };
    submit(over);
    expect(field).toHaveAccessibleDescription(message);
    expect(saveListingAction).not.toHaveBeenCalled();

    submit(highest);
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
    expect(field).not.toHaveAttribute("aria-invalid");
  },
);
