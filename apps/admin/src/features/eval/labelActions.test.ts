import { beforeEach, describe, expect, it, vi } from "vitest";

import { nextTask, submitLabel } from "@/lib/gateway/eval";
import { getPrincipal } from "@/lib/gateway/session";

import { submitLabelAction } from "./labelActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("next/navigation", () => ({
  redirect: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  nextTask: vi.fn(),
  submitLabel: vi.fn(),
}));

const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };
const buyer = { id: "u-b", name: "Buyer", scopes: ["order.read"] };

const nextTaskView = {
  taskId: "t-2",
  question: "q2",
  answer: "a2",
  context: "c2",
  cards: [],
};

const base = {
  taskId: "t-1",
  verdict: "pass" as const,
  critique: "",
  editedAnswer: "",
};

const points = (n: number, ch = "a") => ch.repeat(n);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(labeler);
  vi.mocked(submitLabel).mockResolvedValue({ status: "ok" });
  vi.mocked(nextTask).mockResolvedValue({
    status: "ok",
    task: nextTaskView,
    remaining: 4,
  });
});

describe("submitLabelAction", () => {
  it("submits a pass without critique (Labeling UI: Pass submits without a critique)", async () => {
    const res = await submitLabelAction(base);
    expect(res.ok).toBe(true);
    expect(submitLabel).toHaveBeenCalledTimes(1);
    expect(submitLabel).toHaveBeenCalledWith({
      taskId: "t-1",
      verdict: "pass",
      critique: "",
      editedAnswer: "",
    });
    expect(nextTask).toHaveBeenCalledTimes(1);
    expect(res.ok && res.data).toEqual({ task: nextTaskView, remaining: 4 });
  });

  it("rejects fail without critique (Labeling UI: Fail without a critique is rejected)", async () => {
    for (const critique of ["", "   ", "\n\t"]) {
      const res = await submitLabelAction({
        ...base,
        verdict: "fail",
        critique,
      });
      expect(res).toEqual({
        ok: false,
        error: "Cần nhập nhận xét khi không đạt",
      });
    }
    expect(submitLabel).not.toHaveBeenCalled();
  });

  it("submits fail with critique and edit (Labeling UI: Fail with critique and edited answer)", async () => {
    const res = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: "Sai giá",
      editedAnswer: "Giá là 199.000đ",
    });
    expect(res.ok).toBe(true);
    expect(submitLabel).toHaveBeenCalledTimes(1);
    expect(submitLabel).toHaveBeenCalledWith({
      taskId: "t-1",
      verdict: "fail",
      critique: "Sai giá",
      editedAnswer: "Giá là 199.000đ",
    });
  });

  it("rejects critique over 2000 and edit over 8000 code points (Labeling UI: Text over the limit is refused)", async () => {
    const a = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: points(2001),
    });
    expect(a.ok).toBe(false);
    const b = await submitLabelAction({ ...base, editedAnswer: points(8001) });
    expect(b.ok).toBe(false);
    const c = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: points(1001, "😀"),
    });
    expect(c.ok).toBe(true);
    const d = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: points(2001, "😀"),
    });
    expect(d.ok).toBe(false);
    expect(submitLabel).toHaveBeenCalledTimes(1);
  });

  it("accepts text at the limits counted in code points (Labeling UI: Text at the limit is accepted)", async () => {
    const a = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: points(2000),
      editedAnswer: points(8000),
    });
    expect(a.ok).toBe(true);
    expect(submitLabel).toHaveBeenLastCalledWith({
      taskId: "t-1",
      verdict: "fail",
      critique: points(2000),
      editedAnswer: points(8000),
    });
    const emoji = points(1500, "😀");
    expect(emoji.length).toBe(3000);
    const b = await submitLabelAction({
      ...base,
      verdict: "fail",
      critique: emoji,
    });
    expect(b.ok).toBe(true);
    expect(submitLabel).toHaveBeenLastCalledWith({
      taskId: "t-1",
      verdict: "fail",
      critique: emoji,
      editedAnswer: "",
    });
    expect(submitLabel).toHaveBeenCalledTimes(2);
  });

  it("moves on when the task is gone (Labeling UI: A task that is no longer available is replaced)", async () => {
    vi.mocked(submitLabel).mockResolvedValue({ status: "not_found" });
    const res = await submitLabelAction(base);
    expect(res.ok).toBe(false);
    if (res.ok) return;
    expect(res.code).toBe("task_gone");
    expect(res.error).toBe("Nhiệm vụ không còn khả dụng");
    expect(nextTask).toHaveBeenCalledTimes(1);
    expect(submitLabel).toHaveBeenCalledTimes(1);
  });

  it("does not submit without a verdict or for an account without eval.label (Labeling UI: No verdict means no submit)", async () => {
    const none = await submitLabelAction({ ...base, verdict: "" as never });
    expect(none.ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    let denied: unknown;
    try {
      denied = await submitLabelAction(base);
    } catch {
      denied = { ok: false };
    }
    expect((denied as { ok: boolean }).ok).toBe(false);
    expect(submitLabel).not.toHaveBeenCalled();
  });
});
