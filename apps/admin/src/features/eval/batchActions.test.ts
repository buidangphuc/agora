import { beforeEach, describe, expect, it, vi } from "vitest";

import { createBatch } from "@/lib/gateway/eval";
import { getPrincipal } from "@/lib/gateway/session";

import { createBatchAction } from "./batchActions";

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
  createBatch: vi.fn(),
}));

const admin = { id: "u-a", name: "Admin", scopes: ["eval.admin"] };
const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };

const valid = {
  size: 50,
  criterion: "groundedness",
  audience: "synthetic",
  features: ["price", "stock"],
  goldRatio: 0.1,
  repeatRatio: 0.1,
  doubleRatio: 0.1,
};

const run = (over: Record<string, unknown>) =>
  createBatchAction({ ...valid, ...over } as unknown as Parameters<
    typeof createBatchAction
  >[0]);

const fieldsOf = (res: unknown) =>
  Object.keys(
    (res as { fieldErrors?: Record<string, string> }).fieldErrors ?? {},
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(createBatch).mockResolvedValue({ status: "ok", batchId: "b-1" });
});

describe("createBatchAction", () => {
  it("creates a batch (Eval admin UI: A valid batch is created)", async () => {
    const res = await run({});
    expect(res.ok).toBe(true);
    expect(createBatch).toHaveBeenCalledTimes(1);
    expect(createBatch).toHaveBeenCalledWith(valid);
    expect(res.ok && res.data).toEqual({ batchId: "b-1" });
  });

  it("refuses out-of-range values (Eval admin UI: Out-of-range values are refused)", async () => {
    const cases: [Record<string, unknown>, string][] = [
      [{ size: 0 }, "size"],
      [{ size: 501 }, "size"],
      [{ goldRatio: 0.6 }, "goldRatio"],
      [{ repeatRatio: -0.1 }, "repeatRatio"],
      [{ doubleRatio: 0.6 }, "doubleRatio"],
      [{ doubleRatio: -0.1 }, "doubleRatio"],
    ];
    for (const [over, field] of cases) {
      const res = await run(over);
      expect(res.ok).toBe(false);
      expect(fieldsOf(res)).toContain(field);
    }
    const many = await run({ size: 0, goldRatio: 0.6, repeatRatio: -0.1 });
    expect(fieldsOf(many).sort()).toEqual(["goldRatio", "repeatRatio", "size"]);
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("refuses non-integer and non-finite numbers (Eval admin UI: Out-of-range values are refused)", async () => {
    for (const over of [
      { size: 1.5 },
      { size: Number.NaN },
      { goldRatio: Number.NaN },
      { doubleRatio: Number.POSITIVE_INFINITY },
    ]) {
      expect((await run(over)).ok).toBe(false);
    }
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("accepts boundary values (Eval admin UI: Boundary values are accepted)", async () => {
    const low = await run({
      size: 1,
      goldRatio: 0,
      repeatRatio: 0,
      doubleRatio: 0,
    });
    expect(low.ok).toBe(true);
    const high = await run({
      size: 500,
      goldRatio: 0.5,
      repeatRatio: 0.5,
      doubleRatio: 0.5,
    });
    expect(high.ok).toBe(true);
    expect(createBatch).toHaveBeenCalledTimes(2);
    expect(createBatch).toHaveBeenNthCalledWith(1, {
      ...valid,
      size: 1,
      goldRatio: 0,
      repeatRatio: 0,
      doubleRatio: 0,
    });
    expect(createBatch).toHaveBeenNthCalledWith(2, {
      ...valid,
      size: 500,
      goldRatio: 0.5,
      repeatRatio: 0.5,
      doubleRatio: 0.5,
    });
  });

  it("accepts every audience, criterion and feature name (Eval admin UI: Boundary values are accepted)", async () => {
    for (const audience of ["synthetic", "real", "both"]) {
      expect((await run({ audience })).ok).toBe(true);
    }
    for (const criterion of [
      "relevance",
      "groundedness",
      "safety_scope",
      "language_tone",
    ]) {
      expect((await run({ criterion })).ok).toBe(true);
    }
    const all = ["price", "stock", "returns", "cod", "general"];
    expect((await run({ features: all })).ok).toBe(true);
  });

  it("refuses unknown enum values (Eval admin UI: Unknown enum values are refused)", async () => {
    const cases: [Record<string, unknown>, string][] = [
      [{ features: ["price", "weather"] }, "features"],
      [{ features: [] }, "features"],
      [{ criterion: "helpfulness" }, "criterion"],
      [{ criterion: "" }, "criterion"],
      [{ audience: "nobody" }, "audience"],
      [{ audience: "SYNTHETIC" }, "audience"],
    ];
    for (const [over, field] of cases) {
      const res = await run(over);
      expect(res.ok).toBe(false);
      expect(fieldsOf(res)).toContain(field);
    }
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("denies a labeler (Eval admin UI: A labeler cannot reach batch creation)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(labeler);
    let res: { ok: boolean } | undefined;
    try {
      res = await run({});
    } catch {
      res = { ok: false };
    }
    expect(res?.ok).toBe(false);
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("maps a field-level invalid argument to the field (Eval admin UI: The gateway reports a field error)", async () => {
    vi.mocked(createBatch).mockResolvedValue({
      status: "invalid",
      field: "size",
    });
    const res = await run({});
    expect(res.ok).toBe(false);
    expect(fieldsOf(res)).toEqual(["size"]);
    expect(JSON.stringify(res)).not.toContain("Không tạo được lô");
  });

  it("shows the general message when no field is named (Eval admin UI: No eligible traces shows the general message)", async () => {
    vi.mocked(createBatch).mockResolvedValue({ status: "invalid" });
    const res = await run({});
    expect(res.ok).toBe(false);
    expect(fieldsOf(res)).toEqual([]);
    expect((res as { error?: string }).error).toBe("Không tạo được lô");
  });
});
