import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  type FlowStep,
  type StepOutcome,
  UNEXPECTED_STEP_ERROR,
  useStepperEngine,
} from "./useStepperEngine";

type Id = "details" | "delivery" | "payment";
type Values = { phone: string };

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

function setup(steps: FlowStep<Id, Values>[], values: Values = { phone: "" }) {
  return renderHook(() =>
    useStepperEngine<Id, Values>({ steps, getValues: () => values }),
  );
}

const plain: FlowStep<Id, Values>[] = [
  { id: "details" },
  { id: "delivery" },
  { id: "payment" },
];

describe("useStepperEngine", () => {
  it("rejects an empty step list", () => {
    expect(() =>
      renderHook(() =>
        useStepperEngine<Id, Values>({
          steps: [],
          getValues: () => ({ phone: "" }),
        }),
      ),
    ).toThrow("steps must not be empty");
  });

  it("rejects an empty step list even when initial is given", () => {
    expect(() =>
      renderHook(() =>
        useStepperEngine<Id, Values>({
          steps: [],
          initial: "details",
          getValues: () => ({ phone: "" }),
        }),
      ),
    ).toThrow("steps must not be empty");
  });

  it("rejects an initial step that is not declared", () => {
    expect(() =>
      renderHook(() =>
        useStepperEngine<Id, Values>({
          steps: [{ id: "details" }, { id: "delivery" }],
          initial: "payment",
          getValues: () => ({ phone: "" }),
        }),
      ),
    ).toThrow("initial is not a declared step");
  });

  it("drops the validated flags of a step and its successors when revalidation fails", async () => {
    let valid = true;
    const { result } = setup([
      {
        id: "details",
        validate: (): StepOutcome =>
          valid
            ? { ok: true }
            : { ok: false, kind: "field", fieldErrors: { phone: "required" } },
      },
      { id: "delivery" },
      { id: "payment" },
    ]);
    await act(async () => {
      await result.current.next();
      await result.current.next();
    });
    act(() => {
      result.current.goTo("details");
    });
    valid = false;
    await act(async () => {
      expect(await result.current.next()).toBe(false);
    });
    expect(result.current.validated.size).toBe(0);
    expect(result.current.fieldErrors).toEqual({ phone: "required" });
    act(() => {
      expect(result.current.goTo("payment")).toBe(false);
    });
  });

  it("ignores invalidateFrom for an unknown step without cancelling pending work", async () => {
    const gate = deferred<StepOutcome>();
    const { result } = setup([
      { id: "details", validate: () => gate.promise },
      { id: "delivery" },
    ]);
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.next();
    });
    act(() => {
      result.current.invalidateFrom("payment");
    });
    await act(async () => {
      gate.resolve({ ok: true });
      expect(await pending).toBe(true);
    });
    expect(result.current).toMatchObject({
      current: "delivery",
      status: "idle",
      isBusy: false,
    });
  });

  it("validates each step with its own validator when next is awaited twice before a render", async () => {
    const first = vi.fn((): StepOutcome => ({ ok: true }));
    const second = vi.fn(
      (): StepOutcome => ({
        ok: false,
        kind: "field",
        fieldErrors: { phone: "required" },
      }),
    );
    const { result } = setup([
      { id: "details", validate: first },
      { id: "delivery", validate: second },
      { id: "payment" },
    ]);
    await act(async () => {
      expect(await result.current.next()).toBe(true);
      expect(await result.current.next()).toBe(false);
    });
    expect(first).toHaveBeenCalledTimes(1);
    expect(second).toHaveBeenCalledTimes(1);
    expect(result.current.current).toBe("delivery");
    expect(result.current.validated.has("delivery")).toBe(false);
  });

  it("keeps the submit lock until the task settles, even across navigation", async () => {
    const gate = deferred<undefined>();
    const task = vi.fn(() => gate.promise);
    const { result } = setup(plain);
    let first!: Promise<boolean>;
    act(() => {
      first = result.current.submit(task);
    });
    act(() => {
      result.current.goTo("details");
    });
    await act(async () => {
      expect(await result.current.submit(task)).toBe(false);
    });
    expect(task).toHaveBeenCalledTimes(1);
    await act(async () => {
      gate.resolve(undefined);
      expect(await first).toBe(false);
    });
    expect(result.current.current).toBe("details");
    await act(async () => {
      expect(await result.current.submit(async () => undefined)).toBe(true);
    });
  });

  it("advances in order and marks steps validated", async () => {
    const { result } = setup(plain);
    await act(async () => {
      expect(await result.current.next()).toBe(true);
    });
    expect(result.current.current).toBe("delivery");
    expect([...result.current.validated]).toEqual(["details"]);
  });

  it("passes the current values to validate and exposes field errors", async () => {
    const validate = vi.fn(
      (values: Values): StepOutcome =>
        values.phone
          ? { ok: true }
          : { ok: false, kind: "field", fieldErrors: { phone: "required" } },
    );
    const { result } = setup([{ id: "details", validate }, { id: "delivery" }]);
    await act(async () => {
      expect(await result.current.next()).toBe(false);
    });
    expect(validate).toHaveBeenCalledWith(
      { phone: "" },
      expect.any(AbortSignal),
    );
    expect(result.current).toMatchObject({
      current: "details",
      status: "idle",
      fieldErrors: { phone: "required" },
    });
  });

  it("reports a system failure and a thrown error as status error", async () => {
    const outcomes: (() => StepOutcome)[] = [
      () => ({ ok: false, kind: "system", message: "unavailable" }),
      () => {
        throw new Error("boom");
      },
    ];
    const { result } = setup([
      {
        id: "details",
        validate: () => (outcomes.shift() as () => StepOutcome)(),
      },
      { id: "delivery" },
    ]);
    await act(async () => {
      await result.current.next();
    });
    expect(result.current).toMatchObject({
      status: "error",
      error: "unavailable",
    });
    await act(async () => {
      await result.current.next();
    });
    expect(result.current).toMatchObject({
      status: "error",
      error: UNEXPECTED_STEP_ERROR,
      current: "details",
    });
  });

  it("runs validation once when next is called twice (INV-5)", async () => {
    const gate = deferred<StepOutcome>();
    const validate = vi.fn(() => gate.promise);
    const { result } = setup([{ id: "details", validate }, { id: "delivery" }]);
    let first!: Promise<boolean>;
    let second!: Promise<boolean>;
    act(() => {
      first = result.current.next();
      second = result.current.next();
    });
    expect(result.current.status).toBe("validating");
    expect(result.current.isBusy).toBe(true);
    await act(async () => {
      gate.resolve({ ok: true });
      expect(await second).toBe(false);
      expect(await first).toBe(true);
    });
    expect(validate).toHaveBeenCalledTimes(1);
    expect(result.current.current).toBe("delivery");
  });

  it("runs a submit task once and advances on success (INV-5)", async () => {
    const gate = deferred<undefined>();
    const task = vi.fn(() => gate.promise);
    const { result } = setup(plain);
    let first!: Promise<boolean>;
    let second!: Promise<boolean>;
    act(() => {
      first = result.current.submit(task);
      second = result.current.submit(task);
    });
    expect(result.current.status).toBe("submitting");
    await act(async () => {
      gate.resolve(undefined);
      expect(await second).toBe(false);
      expect(await first).toBe(true);
    });
    expect(task).toHaveBeenCalledTimes(1);
    expect(result.current.current).toBe("delivery");
  });

  it("drops a validation result that resolves after back (INV-6)", async () => {
    const gate = deferred<StepOutcome>();
    let signal: AbortSignal | undefined;
    const { result } = setup([
      { id: "details" },
      {
        id: "delivery",
        validate: (_values, s) => {
          signal = s;
          return gate.promise;
        },
      },
      { id: "payment" },
    ]);
    await act(async () => {
      await result.current.next();
    });
    let late!: Promise<boolean>;
    act(() => {
      late = result.current.next();
    });
    act(() => {
      expect(result.current.back()).toBe(true);
    });
    expect(signal?.aborted).toBe(true);
    await act(async () => {
      gate.resolve({ ok: true });
      expect(await late).toBe(false);
    });
    expect(result.current).toMatchObject({
      current: "details",
      status: "idle",
    });
    expect(result.current.validated.has("delivery")).toBe(false);
  });

  it("drops a late result after reset and after unmount (INV-6)", async () => {
    const gate = deferred<StepOutcome>();
    const { result, unmount } = setup([
      { id: "details", validate: () => gate.promise },
      { id: "delivery" },
    ]);
    let late!: Promise<boolean>;
    act(() => {
      late = result.current.next();
    });
    act(() => result.current.reset());
    expect(result.current.status).toBe("idle");
    let afterReset!: Promise<boolean>;
    act(() => {
      afterReset = result.current.next();
    });
    unmount();
    gate.resolve({ ok: true });
    expect(await late).toBe(false);
    expect(await afterReset).toBe(false);
  });

  it("returns false from back on the first step and stays there", () => {
    const { result } = setup(plain);
    act(() => {
      expect(result.current.back()).toBe(false);
    });
    expect(result.current.current).toBe("details");
  });

  it("refuses goTo past an unvalidated step and allows it once validated (INV-7)", async () => {
    const { result } = setup(plain);
    act(() => {
      expect(result.current.goTo("payment")).toBe(false);
    });
    expect(result.current.current).toBe("details");
    await act(async () => {
      await result.current.next();
      await result.current.next();
    });
    act(() => {
      expect(result.current.goTo("details")).toBe(true);
    });
    act(() => {
      expect(result.current.goTo("payment")).toBe(true);
    });
    expect(result.current.current).toBe("payment");
  });

  it("invalidates later steps when an earlier one is edited", async () => {
    const { result } = setup(plain);
    await act(async () => {
      await result.current.next();
      await result.current.next();
    });
    act(() => {
      result.current.goTo("details");
      result.current.invalidateFrom("details");
    });
    expect(result.current.validated.size).toBe(0);
    act(() => {
      expect(result.current.goTo("payment")).toBe(false);
    });
  });
});
