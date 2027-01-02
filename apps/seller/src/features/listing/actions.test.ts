import { Message, proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo as ContractErrorInfo } from "@fe-platform/contract/errors";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { magicListing } from "@/lib/gateway/ai";
import {
  createListing,
  deleteListing,
  getImageUploadUrl,
  updateListing,
} from "@/lib/gateway/listings";

import {
  type SellState,
  deleteListingAction,
  getUploadUrlAction,
  magicListingAction,
  saveListingAction,
} from "./actions";

vi.mock("@/lib/gateway/ai", () => ({ magicListing: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({
  createListing: vi.fn(),
  updateListing: vi.fn(),
  deleteListing: vi.fn(),
  getImageUploadUrl: vi.fn(),
}));

const initial: SellState = { ok: false, message: "" };

function form(fields: Record<string, string>): FormData {
  const fd = new FormData();
  for (const [k, v] of Object.entries(fields)) fd.set(k, v);
  return fd;
}

const validListing = {
  title: "Phone",
  price: "5000000",
  currency: "VND",
  status: "published",
  stock: "3",
  categoryId: "cat1",
};

beforeEach(() => vi.clearAllMocks());

describe("saveListingAction validation", () => {
  it("requires a title and maps the error to the field", async () => {
    const res = await saveListingAction(
      initial,
      form({ price: "100", stock: "1", categoryId: "c" }),
    );
    expect(res).toEqual({
      ok: false,
      message: "Tiêu đề bắt buộc.",
      error: "Tiêu đề bắt buộc.",
      fieldErrors: { title: "Tiêu đề bắt buộc." },
    });
    expect(createListing).not.toHaveBeenCalled();
  });

  it("rejects a negative or zero price", async () => {
    for (const price of ["-5", "0"]) {
      const res = await saveListingAction(
        initial,
        form({ ...validListing, price }),
      );
      expect(res.ok).toBe(false);
      expect(res.fieldErrors).toEqual({ price: "Giá không hợp lệ." });
    }
  });

  it("rejects negative stock and a missing category together", async () => {
    const res = await saveListingAction(
      initial,
      form({ title: "Phone", price: "10", stock: "-1" }),
    );
    expect(res.fieldErrors).toEqual({
      stock: "Tồn kho không hợp lệ.",
      categoryId: "Chọn ngành hàng.",
    });
    expect(createListing).not.toHaveBeenCalled();
  });
});

describe("saveListingAction create/update", () => {
  it("creates a listing when no id is present", async () => {
    vi.mocked(createListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
    } as never);
    const res = await saveListingAction(initial, form(validListing));
    expect(createListing).toHaveBeenCalledWith(
      expect.objectContaining({ title: "Phone", price: 5000000, stock: 3 }),
    );
    expect(res).toMatchObject({ ok: true, id: "l1" });
    expect(res.message).toContain("Phone");
  });

  it("updates a listing when an id is present", async () => {
    vi.mocked(updateListing).mockResolvedValue({
      id: "l1",
      title: "Phone v2",
    } as never);
    const res = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1" }),
    );
    expect(updateListing).toHaveBeenCalledWith(
      "l1",
      expect.objectContaining({ title: "Phone" }),
    );
    expect(res).toMatchObject({ ok: true, id: "l1" });
  });

  it("returns the saved variants with their server ids", async () => {
    const variants = [
      { id: "v1", name: "Red", stock: 2 },
      { id: "v2", name: "Blue", stock: 4 },
    ];
    for (const status of ["published", "pending_review"]) {
      vi.mocked(updateListing).mockResolvedValue({
        id: "l1",
        title: "Phone",
        status,
        variants,
      } as never);
      const res = await saveListingAction(
        initial,
        form({ ...validListing, id: "l1" }),
      );
      expect(res.variants).toEqual(variants);
    }
  });

  it("maps a PermissionDenied ConnectError to a friendly message", async () => {
    vi.mocked(createListing).mockRejectedValue(
      new ConnectError("nope", Code.PermissionDenied),
    );
    const res = await saveListingAction(initial, form(validListing));
    expect(res).toEqual({
      ok: false,
      message: "Bạn không có quyền chỉnh sửa sản phẩm này.",
      error: "Bạn không có quyền chỉnh sửa sản phẩm này.",
      fieldErrors: undefined,
    });
  });
});

describe("saveListingAction stock", () => {
  it("saveListingAction passes stock delta on update and initial stock on create", async () => {
    vi.mocked(updateListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
    } as never);
    await saveListingAction(
      initial,
      form({
        ...validListing,
        id: "l1",
        stockDelta: "-2",
        variantStockDeltas: JSON.stringify([{ variantId: "v1", delta: 4 }]),
      }),
    );
    expect(updateListing).toHaveBeenCalledWith(
      "l1",
      expect.objectContaining({
        stockDelta: -2,
        variantStockDeltas: [{ variantId: "v1", delta: 4 }],
      }),
    );

    vi.mocked(createListing).mockResolvedValue({
      id: "l2",
      title: "Phone",
    } as never);
    await saveListingAction(initial, form({ ...validListing, stock: "9" }));
    expect(createListing).toHaveBeenCalledWith(
      expect.objectContaining({ stock: 9, stockDelta: 0 }),
    );
  });

  it("a stock delta refused by the server asks the seller to reload", async () => {
    vi.mocked(updateListing).mockRejectedValue(
      new ConnectError("stock below zero", Code.FailedPrecondition),
    );
    const res = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1", stock: "20", stockDelta: "-9" }),
    );
    expect(res.ok).toBe(false);
    expect(res.message).toBe(
      "Tồn kho đã thay đổi hoặc đang được giữ cho đơn hàng. Hãy tải lại trang rồi điều chỉnh lại.",
    );
  });

  it("a delta that would leave negative stock is blocked before any call", async () => {
    const res = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1", stockDelta: "-4" }),
    );
    expect(res.ok).toBe(false);
    expect(res.fieldErrors?.stockDelta).toBeDefined();
    expect(updateListing).not.toHaveBeenCalled();
  });
});

describe("magicListingAction", () => {
  it("returns the AI result on the shared contract", async () => {
    const result = {
      generatedTitle: "T",
      generatedDescription: "D",
      suggestedCategoryId: "c1",
      suggestedPriceMin: 1,
      suggestedPriceMax: 2,
      highlightTags: [],
      comparableCount: 6,
    };
    vi.mocked(magicListing).mockResolvedValue(result);
    const res = await magicListingAction("hint");
    expect(res).toEqual({ ok: true, data: result });
  });

  it("does not invent a suggestion when the AI call throws", async () => {
    vi.mocked(magicListing).mockRejectedValue(new Error("ai down"));
    const res = await magicListingAction("Laptop");
    expect(res).toEqual({
      ok: false,
      error: "AI tạm thời không phản hồi. Vui lòng thử lại.",
    });
  });

  it("asks for a title instead of using a default one", async () => {
    const res = await magicListingAction("   ");
    expect(res.ok).toBe(false);
    expect(magicListing).not.toHaveBeenCalled();
  });
});

describe("getUploadUrlAction", () => {
  it("returns the presigned fields on success", async () => {
    vi.mocked(getImageUploadUrl).mockResolvedValue({
      uploadUrl: "http://put",
      imageKey: "k1",
      publicUrl: "http://pub",
    });
    const res = await getUploadUrlAction("image/png", 2048, "a.png");
    expect(getImageUploadUrl).toHaveBeenCalledWith("image/png", 2048, "a.png");
    expect(res).toMatchObject({
      ok: true,
      uploadUrl: "http://put",
      imageKey: "k1",
    });
  });

  it("returns an error shape when the gateway throws", async () => {
    vi.mocked(getImageUploadUrl).mockRejectedValue(new Error("no creds"));
    const res = await getUploadUrlAction("image/png", 2048);
    expect(res.ok).toBe(false);
    expect(res.message).toBe(
      "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.",
    );
    expect(res.uploadUrl).toBe("");
  });

  it("an image above 10 MB or without content gets no upload URL", async () => {
    const MB = 1024 * 1024;
    const refused = { ok: false, uploadUrl: "", imageKey: "", publicUrl: "" };
    expect(await getUploadUrlAction("image/png", 10 * MB + 1)).toEqual({
      ...refused,
      message: "Kích thước file không vượt quá 10MB.",
    });
    for (const size of [0, -1, 1.5, Number.NaN]) {
      expect(await getUploadUrlAction("image/png", size)).toEqual({
        ...refused,
        message: "File ảnh không có dữ liệu.",
      });
    }
    expect(getImageUploadUrl).not.toHaveBeenCalled();

    vi.mocked(getImageUploadUrl).mockResolvedValue({
      uploadUrl: "http://put",
      imageKey: "k1",
      publicUrl: "http://pub",
    });
    expect((await getUploadUrlAction("image/png", 10 * MB)).ok).toBe(true);
    expect((await getUploadUrlAction("image/png", 1)).ok).toBe(true);
  });
});

describe("deleteListingAction", () => {
  it("deletes, revalidates and returns ok", async () => {
    vi.mocked(deleteListing).mockResolvedValue(undefined);
    const res = await deleteListingAction("l1");
    expect(deleteListing).toHaveBeenCalledWith("l1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller");
    expect(res).toEqual({ ok: true });
  });

  it("returns the error instead of throwing", async () => {
    vi.mocked(deleteListing).mockRejectedValue(new Error("not yours"));
    const res = await deleteListingAction("l1");
    expect(res).toEqual({ ok: false, error: "Xóa sản phẩm thất bại." });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("moderation messages", () => {
  // Scenario: Moderation UI: A save that ends pending is explained
  it("a pending result is reported as waiting for review", async () => {
    vi.mocked(createListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
      status: "pending_review",
    } as never);
    const created = await saveListingAction(initial, form(validListing));
    expect(created.ok).toBe(true);
    expect(created.message).toBe(
      "Tin đăng đã được gửi và đang chờ kiểm duyệt.",
    );
    expect(created.message).not.toContain("đang bán");

    vi.mocked(updateListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
      status: "pending_review",
    } as never);
    const updated = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1" }),
    );
    expect(updated).toMatchObject({ ok: true, id: "l1" });
    expect(updated.message).toBe(
      "Tin đăng đã được gửi và đang chờ kiểm duyệt.",
    );
  });

  it("a published result keeps the selling message", async () => {
    vi.mocked(createListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
      status: "published",
    } as never);
    const res = await saveListingAction(initial, form(validListing));
    expect(res.message).toContain("Đã đăng bán thành công");
  });

  // Scenario: Moderation UI: Write to a banned or held listing is refused
  it("maps failed precondition on update", async () => {
    vi.mocked(updateListing).mockRejectedValue(
      new ConnectError(
        "listing is banned: secret internal",
        Code.FailedPrecondition,
      ),
    );
    const res = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1" }),
    );
    expect(res.ok).toBe(false);
    expect(res.message).toBe(
      "Tin đăng đang bị khóa hoặc tạm ẩn nên không thể chỉnh sửa.",
    );
    expect(res.error).toBe(res.message);
    expect(JSON.stringify(res)).not.toContain("secret internal");
  });

  // Scenario: Moderation UI: Delete of a banned or held listing is refused
  it("maps failed precondition on delete", async () => {
    vi.mocked(deleteListing).mockRejectedValue(
      new ConnectError(
        "listing is banned: secret internal",
        Code.FailedPrecondition,
      ),
    );
    const res = await deleteListingAction("l1");
    expect(res).toEqual({
      ok: false,
      error: "Tin đăng đang bị khóa hoặc tạm ẩn nên không thể xóa.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("an unknown save error returns the generic message, never err.message", async () => {
    vi.mocked(createListing).mockRejectedValue(new Error("db exploded"));
    const res = await saveListingAction(initial, form(validListing));
    expect(res.error).toBe("Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.");
  });

  it("an unknown delete error returns the generic message, never err.message", async () => {
    vi.mocked(deleteListing).mockRejectedValue(new Error("db exploded"));
    const res = await deleteListingAction("l1");
    expect(res).toEqual({ ok: false, error: "Xóa sản phẩm thất bại." });
  });
});

class ErrorInfo extends Message<ErrorInfo> {
  reason = "";
  domain = "";
  constructor(data?: Partial<ErrorInfo>) {
    super();
    proto3.util.initPartial(data, this as unknown as ErrorInfo);
  }
  static readonly runtime = proto3;
  static readonly typeName = "google.rpc.ErrorInfo";
  static readonly fields = proto3.util.newFieldList(() => [
    { no: 1, name: "reason", kind: "scalar", T: 9 },
    { no: 2, name: "domain", kind: "scalar", T: 9 },
  ]);
}

function refusal(code: Code, reason?: string): ConnectError {
  return new ConnectError(
    "refused",
    code,
    undefined,
    reason
      ? [new ErrorInfo({ reason, domain: "listing.platform" })]
      : undefined,
  );
}

describe("saveListingAction refusals of a field", () => {
  const refused = (reason: string, metadata: Record<string, string> = {}) =>
    new ConnectError("refused", Code.InvalidArgument, undefined, [
      {
        type: "google.rpc.ErrorInfo",
        value: new ContractErrorInfo({
          reason,
          domain: "listing",
          metadata,
        }).toBinary(),
      } as never,
    ]);

  it.each([
    ["BRAND_UNKNOWN", {}, "brandCode"],
    ["BRAND_OTHER_TOO_LONG", { max: "50" }, "brandOther"],
    ["ORIGIN_COUNTRY_INVALID", {}, "originCountry"],
    ["WEIGHT_OUT_OF_RANGE", { min: "1", max: "1000000" }, "weightGrams"],
    ["PRICE_OUT_OF_RANGE", { min: "1", max: "1000" }, "price"],
    ["SKU_INVALID", { max: "64" }, "variantSku"],
    ["SKU_TAKEN", { sku: "A1" }, "variantSku"],
  ])("%s names its field", async (reason, metadata, field) => {
    vi.mocked(createListing).mockRejectedValue(refused(reason, metadata));
    const res = await saveListingAction(initial, form(validListing));
    expect(res.fieldErrors).toEqual({ [field]: res.error });
    expect(res.sku).toBe((metadata as { sku?: string }).sku);
  });

  it("marks an edit that waits for review", async () => {
    vi.mocked(updateListing).mockResolvedValue({
      id: "l1",
      title: "Phone",
      status: "pending_review",
    } as never);
    const res = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1" }),
    );
    expect(res.inReview).toBe(true);
  });
});

describe("saveListingAction plan cap", () => {
  it("plan listing limit returns an upgrade url", async () => {
    vi.mocked(createListing).mockRejectedValue(
      refusal(Code.ResourceExhausted, "PLAN_LISTING_LIMIT"),
    );
    const res = await saveListingAction(initial, form(validListing));
    expect(res.ok).toBe(false);
    expect(res.message).toBe(
      "Bạn đã đạt giới hạn số tin đăng của gói hiện tại.",
    );
    expect(res.error).toBe(res.message);
    expect((res as SellState & { upgradeUrl?: string }).upgradeUrl).toBe(
      "/seller/plans",
    );
  });

  it("other resource exhausted has no upgrade url", async () => {
    vi.mocked(createListing).mockRejectedValue(
      refusal(Code.ResourceExhausted, "RATE_LIMITED"),
    );
    const res = await saveListingAction(initial, form(validListing));
    expect(res.ok).toBe(false);
    expect(res.message).not.toContain("giới hạn số tin đăng");
    expect(
      (res as SellState & { upgradeUrl?: string }).upgradeUrl,
    ).toBeUndefined();
  });

  it("resource exhausted without details has no upgrade url", async () => {
    vi.mocked(createListing).mockRejectedValue(refusal(Code.ResourceExhausted));
    const res = await saveListingAction(initial, form(validListing));
    expect(res.ok).toBe(false);
    expect(
      (res as SellState & { upgradeUrl?: string }).upgradeUrl,
    ).toBeUndefined();
  });

  it("permission denied has no upgrade url", async () => {
    vi.mocked(createListing).mockRejectedValue(refusal(Code.PermissionDenied));
    const res = await saveListingAction(initial, form(validListing));
    expect(res.ok).toBe(false);
    expect(
      (res as SellState & { upgradeUrl?: string }).upgradeUrl,
    ).toBeUndefined();
  });

  it("unavailable has no upgrade url", async () => {
    vi.mocked(createListing).mockRejectedValue(refusal(Code.Unavailable));
    const res = await saveListingAction(initial, form(validListing));
    expect(res.ok).toBe(false);
    expect(res.message).not.toContain("giới hạn số tin đăng");
    expect(
      (res as SellState & { upgradeUrl?: string }).upgradeUrl,
    ).toBeUndefined();
  });
});

describe("saveListingAction and the shop", () => {
  function refusal(reason: string) {
    return new ConnectError("no", Code.FailedPrecondition, undefined, [
      new ErrorInfo({ reason, domain: "listing" }),
    ]);
  }

  it("names the shop as the reason of a refusal", async () => {
    vi.mocked(createListing).mockRejectedValue(refusal("SHOP_REQUIRED"));
    const none = await saveListingAction(initial, form(validListing));
    expect(none).toMatchObject({
      ok: false,
      error: "Bạn cần mở gian hàng trước khi đăng sản phẩm.",
      refusal: "shop_required",
    });

    vi.mocked(updateListing).mockRejectedValue(refusal("SHOP_NOT_SELLING"));
    const closed = await saveListingAction(
      initial,
      form({ ...validListing, id: "l1", stockDelta: "2" }),
    );
    expect(closed).toMatchObject({
      ok: false,
      error:
        "Cửa hàng đang không hoạt động nên chưa thể đăng bán. Bạn có thể lưu bản nháp.",
      refusal: "not_selling",
    });
  });
});
