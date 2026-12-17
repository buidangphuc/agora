"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  type FlowStatus,
  type StepOutcome,
  type StepperAction,
  canGoTo,
  initialStepperState,
  previousStep,
  stepperReducer,
} from "./stepperReducer";

export type { FlowStatus, StepOutcome } from "./stepperReducer";

export const UNEXPECTED_STEP_ERROR = "unexpected";

export type FlowStep<Id extends string, Values> = {
  id: Id;
  validate?: (
    values: Values,
    signal: AbortSignal,
  ) => StepOutcome | Promise<StepOutcome>;
};

export type StepperEngineOptions<Id extends string, Values> = {
  steps: readonly FlowStep<Id, Values>[];
  getValues: () => Values;
  initial?: Id;
};

export type StepperSubmitTask = (
  signal: AbortSignal,
) => StepOutcome | undefined | Promise<StepOutcome | undefined>;

export type StepperEngine<Id extends string> = {
  current: Id;
  status: FlowStatus;
  validated: ReadonlySet<Id>;
  fieldErrors: Record<string, string>;
  error: string | null;
  isBusy: boolean;
  next: () => Promise<boolean>;
  back: () => boolean;
  goTo: (id: Id) => boolean;
  invalidateFrom: (id: Id) => void;
  submit: (task: StepperSubmitTask) => Promise<boolean>;
  reset: () => void;
};

/** Headless state for a multi-step client flow: one status union, per-step validation, ordered navigation, late results dropped and a submit lock. Pair it with Stepper for the visual. */
export function useStepperEngine<Id extends string, Values>(
  options: StepperEngineOptions<Id, Values>,
): StepperEngine<Id> {
  const firstStep = options.steps[0]?.id;
  if (firstStep === undefined) {
    throw new Error("useStepperEngine: steps must not be empty");
  }
  const first = options.initial ?? firstStep;
  if (!options.steps.some((step) => step.id === first)) {
    throw new Error("useStepperEngine: initial is not a declared step");
  }
  const [state, setState] = useState(() => initialStepperState<Id>(first));

  const live = useRef(state);
  const latest = useRef({ options, first });
  latest.current = { options, first };
  const locked = useRef(false);
  const submitting = useRef(false);
  const generation = useRef(0);
  const pending = useRef<AbortController | null>(null);

  const dispatch = useCallback((action: StepperAction<Id>) => {
    live.current = stepperReducer(live.current, action);
    setState(live.current);
  }, []);

  const order = useCallback(
    () => latest.current.options.steps.map((s) => s.id),
    [],
  );

  const cancel = useCallback(() => {
    generation.current += 1;
    pending.current?.abort();
    pending.current = null;
    locked.current = false;
  }, []);

  useEffect(() => cancel, [cancel]);

  const run = useCallback(
    async (
      status: "validating" | "submitting",
      task: (signal: AbortSignal) => StepOutcome | Promise<StepOutcome>,
      announce: boolean,
    ): Promise<boolean> => {
      if (locked.current || submitting.current) return false;
      locked.current = true;
      if (status === "submitting") submitting.current = true;
      generation.current += 1;
      const token = generation.current;
      const controller = new AbortController();
      pending.current = controller;
      let outcome: StepOutcome;
      try {
        if (announce) dispatch({ type: "busy", status });
        outcome = await task(controller.signal);
      } catch {
        outcome = { ok: false, kind: "system", message: UNEXPECTED_STEP_ERROR };
      } finally {
        if (status === "submitting") submitting.current = false;
      }
      if (token !== generation.current) return false;
      pending.current = null;
      locked.current = false;
      if (outcome.ok) {
        dispatch({ type: "advance", order: order() });
        return true;
      }
      dispatch({
        type: "invalidate_from",
        from: live.current.current,
        order: order(),
      });
      if (outcome.kind === "field") {
        dispatch({
          type: "field_errors",
          fieldErrors: outcome.fieldErrors,
          message: outcome.message,
        });
        return false;
      }
      dispatch({ type: "system_error", message: outcome.message });
      return false;
    },
    [dispatch, order],
  );

  const next = useCallback(() => {
    const opts = latest.current.options;
    const validate = opts.steps.find(
      (s) => s.id === live.current.current,
    )?.validate;
    return run(
      "validating",
      (signal) =>
        validate ? validate(opts.getValues(), signal) : { ok: true },
      validate !== undefined,
    );
  }, [run]);

  const submit = useCallback(
    (task: StepperSubmitTask) =>
      run(
        "submitting",
        async (signal) => (await task(signal)) ?? { ok: true },
        true,
      ),
    [run],
  );

  const back = useCallback(() => {
    const target = previousStep(order(), live.current.current);
    cancel();
    dispatch({ type: "go", to: target ?? live.current.current });
    return target !== null;
  }, [cancel, dispatch, order]);

  const goTo = useCallback(
    (id: Id) => {
      if (!canGoTo(live.current, order(), id)) return false;
      cancel();
      dispatch({ type: "go", to: id });
      return true;
    },
    [cancel, dispatch, order],
  );

  const invalidateFrom = useCallback(
    (id: Id) => {
      if (!order().includes(id)) return;
      cancel();
      dispatch({ type: "invalidate_from", from: id, order: order() });
    },
    [cancel, dispatch, order],
  );

  const reset = useCallback(() => {
    cancel();
    dispatch({ type: "reset", initial: latest.current.first });
  }, [cancel, dispatch]);

  return useMemo(
    () => ({
      ...state,
      isBusy: state.status === "validating" || state.status === "submitting",
      next,
      back,
      goTo,
      invalidateFrom,
      submit,
      reset,
    }),
    [state, next, back, goTo, invalidateFrom, submit, reset],
  );
}
