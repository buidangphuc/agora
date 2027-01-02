"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import {
  type BlindTaskView,
  type VerdictName,
  nextTask,
  submitLabel,
} from "@/lib/gateway/eval";
import { canLabel } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export interface LabelNext {
  task: BlindTaskView | null;
  remaining: number;
}

export type SubmitLabelActionResult =
  | { ok: true; data: LabelNext }
  | { ok: false; error: string; code?: "task_gone"; next?: LabelNext };

const PATH = "/label";
const MAX_CRITIQUE = 2000;
const MAX_EDIT = 8000;

const fail = (error: string): SubmitLabelActionResult => ({
  ok: false,
  error,
});

const length = (s: string) => Array.from(s).length;

async function loadNext(): Promise<SubmitLabelActionResult> {
  const next = await nextTask();
  switch (next.status) {
    case "ok":
      return { ok: true, data: { task: next.task, remaining: next.remaining } };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(NO_PERMISSION);
    default:
      return fail("Không tải được nhiệm vụ tiếp theo. Vui lòng thử lại.");
  }
}

export async function submitLabelAction(input: {
  taskId: string;
  verdict: VerdictName;
  critique: string;
  editedAnswer: string;
}): Promise<SubmitLabelActionResult> {
  const principal = getPrincipal();
  if (!principal) return redirectGuestToLogin(PATH);
  if (!canLabel(principal)) return fail(NO_PERMISSION);
  if (!input.taskId || (input.verdict !== "pass" && input.verdict !== "fail")) {
    return fail("Vui lòng chọn kết quả");
  }
  if (input.verdict === "fail" && input.critique.trim() === "") {
    return fail("Cần nhập nhận xét khi không đạt");
  }
  if (length(input.critique) > MAX_CRITIQUE) {
    return fail("Nhận xét tối đa 2000 ký tự");
  }
  if (length(input.editedAnswer) > MAX_EDIT) {
    return fail("Câu trả lời chỉnh sửa tối đa 8000 ký tự");
  }

  let res: Awaited<ReturnType<typeof submitLabel>>;
  try {
    res = await submitLabel({
      taskId: input.taskId,
      verdict: input.verdict,
      critique: input.critique,
      editedAnswer: input.editedAnswer,
    });
  } catch {
    res = { status: "unavailable" };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return loadNext();
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(NO_PERMISSION);
    case "not_found":
    case "failed_precondition": {
      const reloaded = await loadNext();
      revalidatePath(PATH);
      return {
        ok: false,
        code: "task_gone",
        error: res.words ?? "Nhiệm vụ không còn khả dụng",
        ...(reloaded.ok ? { next: reloaded.data } : {}),
      };
    }
    case "invalid":
      return fail(res.words ?? "Dữ liệu không hợp lệ; nhãn chưa được gửi.");
    default:
      return fail(res.words ?? "Không gửi được nhãn. Vui lòng thử lại.");
  }
}
