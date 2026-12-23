import { describe, expect, it } from "vitest";
import {
  canGoTo,
  initialStepperState,
  previousStep,
  stepperReducer,
} from "./stepperReducer";

type Id = "details" | "delivery" | "payment";
const order: readonly Id[] = ["details", "delivery", "payment"];

function advance(times: number) {
  let state = initialStepperState<Id>("details");
  for (let i = 0; i < times; i += 1)
    state = stepperReducer(state, { type: "advance", order });
  return state;
}

describe("stepperReducer", () => {
  it("starts idle on the initial step with nothing validated", () => {
    expect(initialStepperState<Id>("details")).toEqual({
      current: "details",
      status: "idle",
      validated: new Set(),
      fieldErrors: {},
      error: null,
    });
  });

  it("marks the current step validated whenever it advances", () => {
    const state = advance(1);
    expect(state.current).toBe("delivery");
    expect([...state.validated]).toEqual(["details"]);
    expect(state.status).toBe("idle");
  });

  it("stays on the last step but still marks it validated", () => {
    const state = advance(3);
    expect(state.current).toBe("payment");
    expect([...state.validated]).toEqual(["details", "delivery", "payment"]);
  });

  it("invalidates a step and every later one, keeping earlier ones", () => {
    const state = stepperReducer(advance(3), {
      type: "invalidate_from",
      from: "delivery",
      order,
    });
    expect([...state.validated]).toEqual(["details"]);
    expect(state.current).toBe("delivery");
  });

  it("keeps the current step when it is at or before the invalidated one", () => {
    const back = stepperReducer(advance(2), { type: "go", to: "details" });
    const state = stepperReducer(back, {
      type: "invalidate_from",
      from: "delivery",
      order,
    });
    expect(state.current).toBe("details");
    expect([...state.validated]).toEqual(["details"]);
  });

  it("ignores an unknown step when invalidating", () => {
    const before = advance(2);
    const after = stepperReducer(before, {
      type: "invalidate_from",
      from: "nope" as Id,
      order,
    });
    expect(after).toBe(before);
  });

  it("keeps field errors on the same step and returns to idle", () => {
    const busy = stepperReducer(advance(1), {
      type: "busy",
      status: "validating",
    });
    const state = stepperReducer(busy, {
      type: "field_errors",
      fieldErrors: { phone: "required" },
      message: "check the form",
    });
    expect(state).toMatchObject({
      current: "delivery",
      status: "idle",
      fieldErrors: { phone: "required" },
      error: "check the form",
    });
  });

  it("records a system error and clears it on the next busy, go or reset", () => {
    const failed = stepperReducer(advance(1), {
      type: "system_error",
      message: "unavailable",
    });
    expect(failed).toMatchObject({ status: "error", error: "unavailable" });
    expect(
      stepperReducer(failed, { type: "busy", status: "submitting" }),
    ).toMatchObject({ status: "submitting", error: null });
    expect(stepperReducer(failed, { type: "go", to: "details" })).toMatchObject(
      { current: "details", status: "idle", error: null },
    );
    expect(
      stepperReducer(failed, { type: "reset", initial: "details" }),
    ).toEqual(initialStepperState<Id>("details"));
  });
});

describe("canGoTo", () => {
  it("allows the current and earlier steps", () => {
    const state = advance(2);
    expect(canGoTo(state, order, "payment")).toBe(true);
    expect(canGoTo(state, order, "details")).toBe(true);
  });

  it("refuses a later step with an unvalidated predecessor", () => {
    const start = initialStepperState<Id>("details");
    expect(canGoTo(start, order, "delivery")).toBe(false);
    expect(canGoTo(advance(1), order, "payment")).toBe(false);
  });

  it("allows a later step once every predecessor is validated", () => {
    const back = stepperReducer(advance(2), { type: "go", to: "details" });
    expect(canGoTo(back, order, "payment")).toBe(true);
  });

  it("refuses an earlier step whose own predecessor is not validated", () => {
    const state = {
      ...advance(2),
      validated: new Set<Id>(["delivery"]),
    };
    expect(canGoTo(state, order, "delivery")).toBe(false);
    expect(canGoTo(state, order, "details")).toBe(true);
  });

  it("refuses an unknown step", () => {
    expect(canGoTo(advance(1), order, "nope" as Id)).toBe(false);
  });
});

describe("previousStep", () => {
  it("returns the step before, or null on the first", () => {
    expect(previousStep(order, "payment")).toBe("delivery");
    expect(previousStep(order, "details")).toBeNull();
  });
});
