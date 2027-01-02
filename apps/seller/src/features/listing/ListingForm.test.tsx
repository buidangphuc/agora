import { violations } from "@fe-platform/ui/testing/axe";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { trackAiInteraction } from "@/lib/analytics/ai";
import { ListingForm } from "./ListingForm";
import {
  getUploadUrlAction,
  magicListingAction,
  saveListingAction,
} from "./actions";

vi.mock("./actions", () => ({
  saveListingAction: vi.fn(),
  magicListingAction: vi.fn(),
  getUploadUrlAction: vi.fn(),
}));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

const named = (text: string) => [
  { group: "color" as const, value: "", customText: text },
];

const categories = [{ id: "cat1", name: "Điện thoại" }];

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(new RegExp(label)), {
    target: { value },
  });
}

function fillValid() {
  fill("Tên sản phẩm", "Phone");
  fireEvent.change(screen.getByLabelText(/Ngành hàng/), {
    target: { value: "cat1" },
  });
  fill("Giá bán", "5000000");
  fill("Kho hàng", "3");
}

const submit = () =>
  fireEvent.submit(
    screen
      .getByRole("button", { name: "Đăng bán ngay" })
      .closest("form") as HTMLFormElement,
  );

beforeEach(() => vi.clearAllMocks());

describe("ListingForm validation", () => {
  it("announces a missing title and sends no request", () => {
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    submit();
    const title = screen.getByLabelText(/Tên sản phẩm/);
    expect(title).toHaveAttribute("aria-invalid", "true");
    const describedBy = title.getAttribute("aria-describedby") ?? "";
    expect(
      document.getElementById(describedBy.split(" ")[0]),
    ).toHaveTextContent("Tiêu đề bắt buộc.");
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it("validates a field on blur", () => {
    render(<ListingForm categories={categories} />);
    const price = screen.getByLabelText(/Giá bán/);
    fireEvent.change(price, { target: { value: "0" } });
    expect(price).not.toHaveAttribute("aria-invalid");
    fireEvent.blur(price);
    expect(price).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByText("Giá không hợp lệ.")).toBeInTheDocument();
  });

  it("requires a category and non-negative stock", () => {
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fill("Tên sản phẩm", "Phone");
    fill("Giá bán", "10");
    fill("Kho hàng", "-1");
    submit();
    expect(screen.getByText("Chọn ngành hàng.")).toBeInTheDocument();
    expect(screen.getByText("Tồn kho không hợp lệ.")).toBeInTheDocument();
    expect(saveListingAction).not.toHaveBeenCalled();
  });
});

describe("ListingForm whole dong prices", () => {
  it("names a fraction in the price and sends no request", () => {
    render(
      <ListingForm
        categories={categories}
        submitLabel="Đăng bán ngay"
        defaults={{
          title: "Phone",
          categoryId: "cat1",
          price: 29990.9,
          stock: 3,
        }}
      />,
    );
    submit();
    expect(screen.getByLabelText(/Giá bán/)).toHaveAccessibleDescription(
      "Giá không hợp lệ.",
    );
    expect(saveListingAction).not.toHaveBeenCalled();
  });

  it("names a fraction at the variant that has it and sends no request", () => {
    render(
      <ListingForm
        categories={categories}
        submitLabel="Đăng bán ngay"
        defaults={{
          variants: [
            { options: named("Đỏ"), price: 1000 },
            { options: named("Xanh"), price: 1000.5 },
          ],
        }}
      />,
    );
    fillValid();
    submit();
    const [red, blue] = screen.getAllByLabelText("Giá (đ)");
    expect(red).not.toHaveAttribute("aria-invalid");
    expect(blue).toHaveAccessibleDescription("Giá phân loại không hợp lệ.");
    expect(saveListingAction).not.toHaveBeenCalled();
  });
});

describe("ListingForm submit", () => {
  it("is pending and non-repeatable, then toasts and shows the success Result", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(saveListingAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();

    const button = screen.getByRole("button", { name: "Đăng bán ngay" });
    await waitFor(() => expect(button).toBeDisabled());
    expect(button).toHaveAttribute("aria-busy", "true");
    submit();
    expect(saveListingAction).toHaveBeenCalledTimes(1);
    // All sections' controls are disabled while pending.
    expect(screen.getByLabelText(/Tên sản phẩm/)).toBeDisabled();

    const sent = vi.mocked(saveListingAction).mock.calls[0][1] as FormData;
    expect(sent.get("title")).toBe("Phone");
    expect(sent.get("categoryId")).toBe("cat1");
    expect(sent.get("price")).toBe("5000000");
    expect(sent.get("imageKeys")).toBe("[]");
    expect(sent.get("variants")).toBe("[]");

    resolve({ ok: true, message: "✓ Đã đăng bán thành công", id: "l1" });
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledWith("Đã lưu"));
    expect(screen.getByText("✓ Đã đăng bán thành công")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xem danh sách" })).toHaveAttribute(
      "href",
      "/seller/products",
    );
  });

  it("edit mode stays on the form with a success Alert", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: "✓ Đã cập nhật thành công",
      id: "l1",
    });
    render(
      <ListingForm
        listingId="l1"
        categories={categories}
        submitLabel="Lưu thay đổi"
        defaults={{
          id: "l1",
          title: "Phone",
          price: 5,
          stock: 1,
          categoryId: "cat1",
        }}
      />,
    );
    fireEvent.submit(
      screen
        .getByRole("button", { name: "Lưu thay đổi" })
        .closest("form") as HTMLFormElement,
    );
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledWith("Đã lưu"));
    expect(screen.getByText("✓ Đã cập nhật thành công")).toBeInTheDocument();
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue("Phone");
  });

  it("surfaces a server error, keeps the values and re-enables submit", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Lỗi: máy chủ",
      error: "Lỗi: máy chủ",
    });
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Lỗi: máy chủ"),
    );
    expect(toastError).toHaveBeenCalledWith("Lỗi: máy chủ");
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue("Phone");
    expect(screen.getByRole("button", { name: "Đăng bán ngay" })).toBeEnabled();
  });

  it("maps server field errors onto the field until it is edited", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Giá không hợp lệ.",
      error: "Giá không hợp lệ.",
      fieldErrors: { price: "Giá không hợp lệ." },
    });
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();
    const price = screen.getByLabelText(/Giá bán/);
    await waitFor(() => expect(price).toHaveAttribute("aria-invalid", "true"));
    fill("Giá bán", "6000000");
    expect(price).not.toHaveAttribute("aria-invalid");
  });

  it("has a sticky action bar on mobile", () => {
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    const bar = screen.getByRole("button", { name: "Đăng bán ngay" })
      .parentElement as HTMLElement;
    expect(bar).toHaveClass("sticky", "bottom-0");
    expect(within(bar).getByRole("link", { name: "Hủy" })).toHaveAttribute(
      "href",
      "/seller/products",
    );
  });
});

describe("Magic Listing", () => {
  const suggestion = {
    generatedTitle: "Phone Pro - Chính hãng",
    generatedDescription: "Mô tả AI",
    suggestedCategoryId: "cat1",
    suggestedPriceMin: 4000000,
    suggestedPriceMax: 5000000,
    highlightTags: ["Chính Hãng"],
    comparableCount: 6,
  };

  it("needs a typed title and never injects a default one", () => {
    render(<ListingForm categories={categories} />);
    expect(screen.getByRole("button", { name: "Tạo gợi ý" })).toBeDisabled();
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue("");
  });

  it("applies suggestions only on request", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    fill("Mô tả chi tiết", "Mô tả của tôi");
    fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));

    await screen.findByTestId("magic-suggestion");
    expect(magicListingAction).toHaveBeenCalledWith("Phone", "");
    // Suggestion shown, form untouched.
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue("Phone");
    expect(screen.getByLabelText(/Mô tả chi tiết/)).toHaveValue(
      "Mô tả của tôi",
    );

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng: Tiêu đề" }));
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue(
      "Phone Pro - Chính hãng",
    );
    expect(screen.getByLabelText(/Mô tả chi tiết/)).toHaveValue(
      "Mô tả của tôi",
    );
  });

  it("Áp dụng tất cả fills title, description and price", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));
    await screen.findByTestId("magic-suggestion");
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue(
      "Phone Pro - Chính hãng",
    );
    expect(screen.getByLabelText(/Mô tả chi tiết/)).toHaveValue("Mô tả AI");
    expect(screen.getByLabelText(/Giá bán/)).toHaveValue("4.000.000");
  });

  it("submits the applied suggestion values", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    vi.mocked(saveListingAction).mockResolvedValue({ ok: true } as never);
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));
    await screen.findByTestId("magic-suggestion");
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    submit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(1));
    const sent = vi
      .mocked(saveListingAction)
      .mock.calls[0].find((arg) => arg instanceof FormData) as FormData;
    expect(sent.get("title")).toBe("Phone Pro - Chính hãng");
    expect(sent.get("description")).toBe("Mô tả AI");
    expect(sent.get("price")).toBe("4000000");
  });

  it("a failure shows an Alert with retry and leaves the form editable", async () => {
    vi.mocked(magicListingAction)
      .mockResolvedValueOnce({
        ok: false,
        error: "AI tạm thời không phản hồi.",
      })
      .mockResolvedValueOnce({ ok: true, data: suggestion });
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("AI tạm thời không phản hồi.");
    expect(toastError).toHaveBeenCalledWith("AI tạm thời không phản hồi.");
    expect(screen.getByLabelText(/Tên sản phẩm/)).toBeEnabled();

    fireEvent.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await screen.findByTestId("magic-suggestion");
    expect(magicListingAction).toHaveBeenCalledTimes(2);
  });
});

describe("variants and uploads", () => {
  it("serialises variants with options into the hidden input", () => {
    render(
      <ListingForm
        categories={categories}
        defaults={{ variants: [{ id: "v1", options: named("Đỏ"), stock: 2 }] }}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    const hidden = document.querySelector(
      'input[name="variants"]',
    ) as HTMLInputElement;
    // The blank row is not sent.
    expect(JSON.parse(hidden.value)).toEqual([
      { id: "v1", options: named("Đỏ"), stock: 2 },
    ]);
  });

  it("rejects non-image files", async () => {
    render(<ListingForm categories={categories} />);
    const input = document.querySelector(
      'input[type="file"]',
    ) as HTMLInputElement;
    fireEvent.change(input, {
      target: { files: [new File(["x"], "a.txt", { type: "text/plain" })] },
    });
    await screen.findByText("Chỉ chấp nhận file hình ảnh.");
    expect(getUploadUrlAction).not.toHaveBeenCalled();
  });
});

describe("Magic Listing edited ai_interaction", () => {
  const draft = {
    generatedTitle: "Phone Pro - Chính hãng",
    generatedDescription: "Mô tả AI",
    suggestedCategoryId: "cat1",
    suggestedPriceMin: 4000000,
    suggestedPriceMax: 5000000,
    highlightTags: ["Chính Hãng"],
    comparableCount: 6,
  };

  function events(action?: string) {
    return vi
      .mocked(trackAiInteraction)
      .mock.calls.map(([surface, a, listingId]) => ({
        surface,
        action: a,
        listingId,
      }))
      .filter((e) => action === undefined || e.action === action);
  }

  async function generate(count: number) {
    fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));
    await waitFor(() =>
      expect(magicListingAction).toHaveBeenCalledTimes(count),
    );
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(count));
  }

  beforeEach(() => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: draft,
    });
  });

  // Scenario: Changing an applied field reports edited once
  it("reports edited once after apply", async () => {
    render(<ListingForm categories={categories} listingId="lst_5" />);
    fill("Tên sản phẩm", "Phone");
    await generate(1);
    expect(events("shown")[0]).toEqual({
      surface: "magic_listing",
      action: "shown",
      listingId: "lst_5",
    });

    // Editing before any apply queues nothing.
    fill("Tên sản phẩm", "Phone 2");
    fill("Mô tả chi tiết", "tự viết");
    expect(events("edited")).toEqual([]);

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    expect(events("accepted")).toEqual([
      { surface: "magic_listing", action: "accepted", listingId: "lst_5" },
    ]);
    // The apply itself is not an edit.
    expect(events("edited")).toEqual([]);

    fill("Tên sản phẩm", "Phone Pro - Chính hãng!");
    fill("Mô tả chi tiết", "Mô tả AI đã sửa");
    expect(events("edited")).toEqual([
      { surface: "magic_listing", action: "edited", listingId: "lst_5" },
    ]);
  });

  it("reports edited once after apply: a field that was never applied queues none", async () => {
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    await generate(1);

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng: Tiêu đề" }));
    fill("Mô tả chi tiết", "không áp dụng");
    fill("Kho hàng", "9");
    expect(events("edited")).toEqual([]);

    fill("Tên sản phẩm", "Tiêu đề đã sửa");
    expect(events("edited")).toHaveLength(1);
  });

  it("reports edited once after apply: editing the applied price counts", async () => {
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    await generate(1);
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    fill("Giá bán", "4500000");
    expect(events("edited")).toHaveLength(1);
  });

  // Scenario: A new draft starts a new cycle
  it("reports edited once after apply: a new draft starts a new cycle", async () => {
    render(<ListingForm categories={categories} />);
    fill("Tên sản phẩm", "Phone");
    await generate(1);
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    fill("Tên sản phẩm", "Sửa lần 1");
    expect(events("edited")).toHaveLength(1);

    await generate(2);
    expect(events("shown")).toHaveLength(2);
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    expect(events("accepted")).toHaveLength(2);
    fill("Tên sản phẩm", "Sửa lần 2");
    fill("Mô tả chi tiết", "Sửa mô tả lần 2");
    expect(events("edited")).toHaveLength(2);
  });
});

describe("ListingForm plan cap", () => {
  const capMessage = "Bạn đã đạt giới hạn số tin đăng của gói hiện tại.";

  it("cap refusal shows the upgrade link and keeps the typed value", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: capMessage,
      error: capMessage,
      upgradeUrl: "/seller/plans",
    });
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(capMessage),
    );
    expect(screen.getByRole("link", { name: "Nâng cấp gói" })).toHaveAttribute(
      "href",
      "/seller/plans",
    );
    expect(screen.getByLabelText(/Tên sản phẩm/)).toHaveValue("Phone");
  });

  it("other resource exhaustion shows no upgrade link", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Quá nhiều yêu cầu.",
      error: "Quá nhiều yêu cầu.",
    });
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Quá nhiều yêu cầu."),
    );
    expect(screen.queryByRole("link", { name: "Nâng cấp gói" })).toBeNull();
  });
});

describe("ListingForm stock adjust", () => {
  const editDefaults = {
    id: "l1",
    title: "Phone",
    price: 5,
    stock: 3,
    categoryId: "cat1",
    variants: [{ id: "v1", options: named("Red"), stock: 2 }],
  };
  const renderEdit = () =>
    render(
      <ListingForm
        listingId="l1"
        categories={categories}
        submitLabel="Lưu thay đổi"
        defaults={editDefaults}
      />,
    );
  const submitEdit = () =>
    fireEvent.submit(
      screen
        .getByRole("button", { name: "Lưu thay đổi" })
        .closest("form") as HTMLFormElement,
    );

  it("edit form shows stock read-only and sends only the delta", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: "ok",
      id: "l1",
    });
    renderEdit();
    expect(screen.queryByLabelText(/Kho hàng/)).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText(/Điều chỉnh tồn kho$/), {
      target: { value: "5" },
    });
    expect(screen.getByText(/Tồn kho sau khi lưu: 8/)).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText(/Điều chỉnh tồn kho \(Red\)/), {
      target: { value: "-1" },
    });
    submitEdit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalled());
    const sent = vi.mocked(saveListingAction).mock.calls[0][1] as FormData;
    expect(sent.get("stockDelta")).toBe("5");
    expect(JSON.parse(String(sent.get("variantStockDeltas")))).toEqual([
      { variantId: "v1", delta: -1 },
    ]);
    expect(sent.get("stock")).toBe("3");
  });

  it("negative result is blocked inline", () => {
    renderEdit();
    fireEvent.change(screen.getByLabelText(/Điều chỉnh tồn kho$/), {
      target: { value: "-4" },
    });
    fireEvent.blur(screen.getByLabelText(/Điều chỉnh tồn kho$/));
    submitEdit();
    expect(saveListingAction).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/Điều chỉnh tồn kho$/)).toBeInvalid();
    expect(
      screen.getByText("Tồn kho sau điều chỉnh không được âm."),
    ).toBeInTheDocument();
  });

  it("server stock conflict shows reload message", async () => {
    const message =
      "Tồn kho đã thay đổi hoặc đang được giữ cho đơn hàng. Hãy tải lại trang rồi điều chỉnh lại.";
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message,
      error: message,
    });
    renderEdit();
    fireEvent.change(screen.getByLabelText(/Điều chỉnh tồn kho$/), {
      target: { value: "-2" },
    });
    submitEdit();
    await screen.findByText(message);
    expect(screen.getByLabelText(/Điều chỉnh tồn kho$/)).toHaveValue(-2);
  });

  const variant = (id: string, name: string, stock: number) => ({
    id,
    listingId: "l1",
    name,
    options: named(name),
    sku: "",
    price: 5,
    stock,
    imageUrl: "",
  });

  it("a second save sends the server id of a variant added by the first", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: "ok",
      id: "l1",
      variants: [variant("v1", "Red", 2), variant("v2", "Blue", 4)],
    });
    renderEdit();
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    fireEvent.change(screen.getAllByLabelText("Màu sắc")[1], {
      target: { value: ":other" },
    });
    fireEvent.change(screen.getAllByLabelText("Màu sắc khác")[1], {
      target: { value: "Blue" },
    });
    fireEvent.change(screen.getByLabelText(/^Kho$/), {
      target: { value: "4" },
    });
    submitEdit();
    await screen.findByLabelText(/Điều chỉnh tồn kho \(Blue\)/);
    submitEdit();
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(2));
    const sent = vi
      .mocked(saveListingAction)
      .mock.calls.map((c) =>
        JSON.parse(String((c[1] as FormData).get("variants"))).map(
          (v: { id?: string; options: { customText: string }[] }) => [
            v.id,
            v.options[0].customText,
          ],
        ),
      );
    expect(sent).toEqual([
      [
        ["v1", "Red"],
        [undefined, "Blue"],
      ],
      [
        ["v1", "Red"],
        ["v2", "Blue"],
      ],
    ]);
  });

  it("a save keeps a new row without options so the seller can finish it", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: true,
      message: "ok",
      id: "l1",
      variants: [variant("v1", "Red", 9)],
    });
    renderEdit();
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    fireEvent.change(screen.getByLabelText(/^Kho$/), {
      target: { value: "4" },
    });
    submitEdit();
    await screen.findByText("9");
    expect(screen.getByLabelText(/^Kho$/)).toHaveValue(4);
  });

  it("a new variant row keeps an initial stock field", () => {
    renderEdit();
    fireEvent.click(screen.getByRole("button", { name: "Thêm phân loại" }));
    expect(screen.getAllByLabelText(/^Kho$/)).toHaveLength(1);
  });
});

describe("ListingForm upload", () => {
  it("upload PUT carries the requested content type", async () => {
    vi.mocked(getUploadUrlAction).mockResolvedValue({
      ok: true,
      message: "",
      uploadUrl: "http://put",
      imageKey: "k1",
      publicUrl: "http://pub",
    });
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200 });
    vi.stubGlobal("fetch", fetchMock);
    render(<ListingForm categories={categories} />);
    const input = document.querySelector(
      'input[type="file"]',
    ) as HTMLInputElement;
    fireEvent.change(input, {
      target: {
        files: [new File(["x"], "a.webp", { type: "image/webp" })],
      },
    });
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(getUploadUrlAction).toHaveBeenCalledWith("image/webp", 1, "a.webp");
    expect(fetchMock.mock.calls[0][1].headers["Content-Type"]).toBe(
      "image/webp",
    );
    vi.unstubAllGlobals();
  });

  it("an image above 10 MB or without content asks for no upload URL", async () => {
    render(<ListingForm categories={categories} />);
    const input = document.querySelector(
      'input[type="file"]',
    ) as HTMLInputElement;
    const pick = (size: number) =>
      fireEvent.change(input, {
        target: {
          files: [
            new File([new Uint8Array(size)], "a.png", { type: "image/png" }),
          ],
        },
      });
    pick(10 * 1024 * 1024 + 1);
    await screen.findByText("Kích thước file không vượt quá 10MB.");
    pick(0);
    await screen.findByText("File ảnh không có dữ liệu.");
    expect(getUploadUrlAction).not.toHaveBeenCalled();
  });
});

describe("ListingForm accessibility", () => {
  const variants = [
    { id: "v1", options: named("Đỏ"), stock: 2, price: 1000 },
    { id: "v2", options: named("Xanh"), stock: 4, price: 1000.5 },
  ];

  it("a new listing with two variants has no axe violations, before and after a refused submit", async () => {
    render(
      <ListingForm
        categories={categories}
        submitLabel="Đăng bán ngay"
        defaults={{ imageKeys: ["k1"], variants }}
      />,
    );
    expect(await violations(document.body)).toEqual([]);
    submit();
    expect(
      document.querySelectorAll("[aria-invalid=true]").length,
    ).toBeGreaterThanOrEqual(5);
    expect(await violations(document.body)).toEqual([]);
  });

  it("the stock changes of a saved listing have no axe violations", async () => {
    render(
      <ListingForm
        listingId="l1"
        categories={categories}
        defaults={{ id: "l1", title: "Phone", price: 5, stock: 1, variants }}
      />,
    );
    expect(await violations(document.body)).toEqual([]);
  });
});

describe("ListingForm and a shop that does not sell", () => {
  it("offers to save as a draft and keeps what was typed", async () => {
    vi.mocked(saveListingAction).mockResolvedValue({
      ok: false,
      message: "Cửa hàng đang không hoạt động",
      error: "Cửa hàng đang không hoạt động",
      refusal: "not_selling",
    });
    render(<ListingForm categories={categories} submitLabel="Đăng bán ngay" />);
    fillValid();
    submit();
    const draft = await screen.findByRole("button", { name: "Lưu bản nháp" });
    fireEvent.click(draft);
    await waitFor(() => expect(saveListingAction).toHaveBeenCalledTimes(2));
    const sent = vi.mocked(saveListingAction).mock.calls[1][1];
    expect(sent.get("status")).toBe("draft");
    expect(sent.get("title")).toBe("Phone");
  });
});
