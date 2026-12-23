export type FlowStatus = "idle" | "validating" | "submitting" | "error";

export type StepOutcome =
  | { ok: true }
  | {
      ok: false;
      kind: "field";
      fieldErrors: Record<string, string>;
      message?: string;
    }
  | { ok: false; kind: "system"; message: string };

export type StepperState<Id extends string> = {
  current: Id;
  status: FlowStatus;
  validated: ReadonlySet<Id>;
  fieldErrors: Record<string, string>;
  error: string | null;
};

export type StepperAction<Id extends string> =
  | { type: "busy"; status: "validating" | "submitting" }
  | { type: "advance"; order: readonly Id[] }
  | {
      type: "field_errors";
      fieldErrors: Record<string, string>;
      message?: string;
    }
  | { type: "system_error"; message: string }
  | { type: "go"; to: Id }
  | { type: "invalidate_from"; from: Id; order: readonly Id[] }
  | { type: "reset"; initial: Id };

const NO_ERRORS: Record<string, string> = {};

export function initialStepperState<Id extends string>(
  initial: Id,
): StepperState<Id> {
  return {
    current: initial,
    status: "idle",
    validated: new Set<Id>(),
    fieldErrors: NO_ERRORS,
    error: null,
  };
}

export function previousStep<Id extends string>(
  order: readonly Id[],
  current: Id,
): Id | null {
  const index = order.indexOf(current);
  return index > 0 ? (order[index - 1] ?? null) : null;
}

export function canGoTo<Id extends string>(
  state: StepperState<Id>,
  order: readonly Id[],
  to: Id,
): boolean {
  const target = order.indexOf(to);
  if (target < 0) return false;
  return order.slice(0, target).every((id) => state.validated.has(id));
}

export function stepperReducer<Id extends string>(
  state: StepperState<Id>,
  action: StepperAction<Id>,
): StepperState<Id> {
  switch (action.type) {
    case "busy":
      return {
        ...state,
        status: action.status,
        fieldErrors: NO_ERRORS,
        error: null,
      };
    case "advance": {
      const validated = new Set(state.validated);
      validated.add(state.current);
      const index = action.order.indexOf(state.current);
      return {
        current: action.order[index + 1] ?? state.current,
        status: "idle",
        validated,
        fieldErrors: NO_ERRORS,
        error: null,
      };
    }
    case "field_errors":
      return {
        ...state,
        status: "idle",
        fieldErrors: action.fieldErrors,
        error: action.message ?? null,
      };
    case "system_error":
      return {
        ...state,
        status: "error",
        fieldErrors: NO_ERRORS,
        error: action.message,
      };
    case "go":
      return {
        ...state,
        current: action.to,
        status: "idle",
        fieldErrors: NO_ERRORS,
        error: null,
      };
    case "invalidate_from": {
      const from = action.order.indexOf(action.from);
      if (from < 0) return state;
      const stale = new Set(action.order.slice(from));
      return {
        ...state,
        current:
          action.order.indexOf(state.current) > from
            ? action.from
            : state.current,
        status: "idle",
        validated: new Set([...state.validated].filter((id) => !stale.has(id))),
        fieldErrors: NO_ERRORS,
        error: null,
      };
    }
    case "reset":
      return initialStepperState(action.initial);
  }
}
