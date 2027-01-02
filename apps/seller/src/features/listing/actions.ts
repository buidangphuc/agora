"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import {
  type ShopRefusal,
  shopRefusalOf,
} from "@/features/seller/domain/shopRefusal";
import { type ActionResult, fail, ok } from "@/lib/action-result";
import { type ViewMagicListing, magicListing } from "@/lib/gateway/ai";
import {
  type ViewVariant,
  createListing,
  deleteListing,
  getImageUploadUrl,
  updateListing,
} from "@/lib/gateway/listings";
import { ErrorInfo, errorReasons } from "@fe-platform/contract/errors";
import { imageSizeError } from "./domain/image";
import {
  type FieldErrors,
  type SellField,
  validateListingFields,
} from "./domain/validation";

export interface SellState {
  ok: boolean;
  /** Success confirmation, or the failure text (mirrored in `error`). */
  message: string;
  /** Failure text; the field name `error` of the shared mutation contract. */
  error?: string;
  /** Server-side validation errors keyed by the form field they belong to. */
  fieldErrors?: FieldErrors;
  id?: string;
  variants?: ViewVariant[];
  upgradeUrl?: string;
  refusal?: ShopRefusal;
  inReview?: boolean;
  sku?: string;
}

const STOCK_CONFLICT_MESSAGE =
  "Tồn kho đã thay đổi hoặc đang được giữ cho đơn hàng. Hãy tải lại trang rồi điều chỉnh lại.";

const REFUSED_FIELDS: Record<string, SellField> = {
  BRAND_UNKNOWN: "brandCode",
  BRAND_OTHER_TOO_LONG: "brandOther",
  ORIGIN_COUNTRY_INVALID: "originCountry",
  WEIGHT_OUT_OF_RANGE: "weightGrams",
  PRICE_OUT_OF_RANGE: "price",
  SKU_INVALID: "variantSku",
  SKU_TAKEN: "variantSku",
};

const PENDING_MESSAGE = "Tin đăng đã được gửi và đang chờ kiểm duyệt.";

function failState(
  message: string,
  fieldErrors?: SellState["fieldErrors"],
): SellState {
  return { ok: false, message, error: message, fieldErrors };
}

function readInput(formData: FormData) {
  const imageKeysRaw = formData.get("imageKeys");
  let imageKeys: string[] = [];
  if (typeof imageKeysRaw === "string" && imageKeysRaw.trim() !== "") {
    try {
      imageKeys = JSON.parse(imageKeysRaw);
    } catch {
      imageKeys = imageKeysRaw
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
    }
  }
  const variantDeltasRaw = formData.get("variantStockDeltas");
  let variantStockDeltas: { variantId: string; delta: number }[] = [];
  if (typeof variantDeltasRaw === "string" && variantDeltasRaw.trim() !== "") {
    try {
      variantStockDeltas = JSON.parse(variantDeltasRaw);
    } catch {}
  }
  const variantsRaw = formData.get("variants");
  let variants = [];
  if (typeof variantsRaw === "string" && variantsRaw.trim() !== "") {
    try {
      variants = JSON.parse(variantsRaw);
    } catch {}
  }
  return {
    title: String(formData.get("title") ?? "").trim(),
    description: String(formData.get("description") ?? "").trim(),
    price: Number(formData.get("price") ?? 0),
    currency: String(formData.get("currency") ?? "VND"),
    status: String(formData.get("status") ?? "published"),
    imageKeys,
    categoryId: String(formData.get("categoryId") ?? "").trim(),
    stock: Number(formData.get("stock") ?? 0),
    brandCode: String(formData.get("brandCode") ?? "").trim(),
    brandOther: String(formData.get("brandOther") ?? "").trim(),
    originCountry: String(formData.get("originCountry") ?? "").trim(),
    weightGrams: formData.get("weightGrams")
      ? Number(formData.get("weightGrams"))
      : undefined,
    stockDelta: Number(formData.get("stockDelta") || 0),
    variantStockDeltas,
    variants,
  };
}

/**
 * Server Action: generate SEO title/description/price via ai (through the
 * gateway). There is no local fallback: when the AI call fails the seller gets
 * an error and keeps editing by hand (no invented suggestions).
 */
export async function magicListingAction(
  titleHint: string,
  categoryHint = "",
  imageUrl = "",
): Promise<ActionResult<ViewMagicListing>> {
  const hint = titleHint.trim();
  if (!hint) return fail("Nhập tên sản phẩm trước khi dùng gợi ý AI.");
  try {
    const result = await magicListing(hint, categoryHint, imageUrl);
    if (result?.generatedDescription || result?.generatedTitle) {
      return ok(result);
    }
    return fail("AI chưa có gợi ý cho sản phẩm này.");
  } catch {
    return fail("AI tạm thời không phản hồi. Vui lòng thử lại.");
  }
}

/** Server Action: get a presigned S3 PUT URL for uploading an image. */
export async function getUploadUrlAction(
  contentType: string,
  sizeBytes: number,
  filename?: string,
) {
  const refused = { ok: false, uploadUrl: "", imageKey: "", publicUrl: "" };
  const sizeError = imageSizeError(sizeBytes);
  if (sizeError) return { ...refused, message: sizeError };
  try {
    const res = await getImageUploadUrl(contentType, sizeBytes, filename);
    return { ok: true, message: "", ...res };
  } catch (err) {
    return { ...refused, message: errorText(err, "seller") };
  }
}

/** Unified Server Action: create or update listing. */
export async function saveListingAction(
  _prev: SellState,
  formData: FormData,
): Promise<SellState> {
  const id = String(formData.get("id") ?? "").trim();
  const input = readInput(formData);

  const fieldErrors = validateListingFields(input);
  const firstError = Object.values(fieldErrors)[0];
  if (firstError) return failState(firstError, fieldErrors);

  try {
    if (id) {
      const listing = await updateListing(id, input);
      revalidatePath("/");
      revalidatePath("/seller");
      revalidatePath(`/listing/${id}`);
      return {
        ok: true,
        message:
          listing.status === "pending_review"
            ? PENDING_MESSAGE
            : `✓ Đã cập nhật thành công "${listing.title}"!`,
        id: listing.id,
        variants: listing.variants,
        inReview: listing.status === "pending_review" || undefined,
      };
    }

    const listing = await createListing(input);
    revalidatePath("/");
    revalidatePath("/seller");
    if (listing.status === "pending_review") {
      return { ok: true, message: PENDING_MESSAGE, id: listing.id };
    }
    return {
      ok: true,
      message: `✓ Đã đăng bán thành công "${listing.title}"!`,
      id: listing.id,
    };
  } catch (err) {
    if (err instanceof ConnectError && err.code === Code.PermissionDenied) {
      return failState("Bạn không có quyền chỉnh sửa sản phẩm này.");
    }
    if (
      err instanceof ConnectError &&
      err.code === Code.ResourceExhausted &&
      errorReasons(err).includes("PLAN_LISTING_LIMIT")
    ) {
      return {
        ...failState(
          refusalText(err, "seller") ??
            "Bạn đã đạt giới hạn số tin đăng của gói hiện tại.",
        ),
        upgradeUrl: "/seller/plans",
      };
    }
    const refusal = shopRefusalOf(err);
    if (refusal) {
      return { ...failState(errorText(err, "seller")), refusal };
    }
    const words = refusalText(err, "seller");
    if (words) {
      const reason = errorReasons(err).find((r) =>
        Object.hasOwn(REFUSED_FIELDS, r),
      );
      if (!reason) return failState(words);
      return {
        ...failState(words, { [REFUSED_FIELDS[reason]]: words }),
        sku: (err as ConnectError)
          .findDetails(ErrorInfo)
          .find((info) => info.reason === reason)?.metadata.sku,
      };
    }
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      if (input.stockDelta !== 0 || input.variantStockDeltas.length > 0) {
        return failState(STOCK_CONFLICT_MESSAGE);
      }
      return failState(
        "Tin đăng đang bị khóa hoặc tạm ẩn nên không thể chỉnh sửa.",
      );
    }
    return failState(errorText(err, "seller"));
  }
}

/** Server Action: delete listing. */
export async function deleteListingAction(id: string): Promise<ActionResult> {
  try {
    await deleteListing(id);
  } catch (err) {
    const words = refusalText(err, "seller");
    if (words) return fail(words);
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail("Tin đăng đang bị khóa hoặc tạm ẩn nên không thể xóa.");
    }
    return fail("Xóa sản phẩm thất bại.");
  }
  revalidatePath("/");
  revalidatePath("/seller");
  return ok();
}
