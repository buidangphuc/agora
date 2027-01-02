"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { type AudienceName, createBatch } from "@/lib/gateway/eval";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { CRITERIA, FEATURES } from "./batchLists";

export interface CreateBatchInput {
  size: number;
  criterion: string;
  audience: AudienceName;
  features: string[];
  goldRatio: number;
  repeatRatio: number;
  doubleRatio: number;
}

export type CreateBatchActionResult =
  | { ok: true; data: { batchId: string } }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

const PATH = "/admin/eval/batches";
const GENERAL_ERROR = "Không tạo được lô";
const AUDIENCES = ["synthetic", "real", "both"];
const CRITERION_NAMES = CRITERIA.map(([value]) => value);
const FEATURE_NAMES = FEATURES.map(([value]) => value);

const isNum = (n: unknown): n is number =>
  typeof n === "number" && Number.isFinite(n);

const fieldFail = (
  fieldErrors: Record<string, string>,
): CreateBatchActionResult => ({
  ok: false,
  error: "Dữ liệu không hợp lệ",
  fieldErrors,
});

function validate(input: CreateBatchInput): Record<string, string> {
  const errors: Record<string, string> = {};
  if (
    !isNum(input.size) ||
    !Number.isInteger(input.size) ||
    input.size < 1 ||
    input.size > 500
  ) {
    errors.size = "Kích thước phải từ 1 đến 500";
  }
  if (!CRITERION_NAMES.includes(input.criterion)) {
    errors.criterion = "Tiêu chí không hợp lệ";
  }
  if (!AUDIENCES.includes(input.audience)) {
    errors.audience = "Đối tượng không hợp lệ";
  }
  if (
    !Array.isArray(input.features) ||
    input.features.length === 0 ||
    !input.features.every((f) => FEATURE_NAMES.includes(f))
  ) {
    errors.features = "Tính năng không hợp lệ";
  }
  for (const key of ["goldRatio", "repeatRatio", "doubleRatio"] as const) {
    const v = input[key];
    if (!isNum(v) || v < 0 || v > 0.5) {
      errors[key] = "Tỷ lệ phải từ 0 đến 0.5";
    }
  }
  return errors;
}

export async function createBatchAction(
  input: CreateBatchInput,
): Promise<CreateBatchActionResult> {
  const { principal, allowed } = requirePermission("eval.admin");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return { ok: false, error: NO_PERMISSION };

  const errors = validate(input);
  if (Object.keys(errors).length > 0) return fieldFail(errors);

  let res: Awaited<ReturnType<typeof createBatch>>;
  try {
    res = await createBatch({
      size: input.size,
      criterion: input.criterion,
      audience: input.audience,
      features: input.features,
      goldRatio: input.goldRatio,
      repeatRatio: input.repeatRatio,
      doubleRatio: input.doubleRatio,
    });
  } catch {
    res = { status: "unavailable" };
  }
  if ("words" in res && res.words) {
    return res.status === "invalid" && res.field
      ? {
          ok: false,
          error: res.words,
          fieldErrors: { [res.field]: res.words },
        }
      : { ok: false, error: res.words };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return { ok: true, data: { batchId: res.batchId } };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return { ok: false, error: NO_PERMISSION };
    case "invalid":
      return res.field
        ? fieldFail({ [res.field]: "Giá trị không hợp lệ" })
        : { ok: false, error: GENERAL_ERROR };
    default:
      return { ok: false, error: GENERAL_ERROR };
  }
}
