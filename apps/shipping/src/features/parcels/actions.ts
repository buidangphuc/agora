"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { attempt, canEdit, enter } from "@/lib/session";

import {
  MAX_MOVES,
  MAX_NOTE,
  type MoveInput,
  type MoveOutcome,
  type MoveProblem,
  type MoveResultRow,
} from "./domain/moves";

interface WireResult {
  code: string;
  outcome: { case?: string; value?: unknown };
}

function resultRow({ code, outcome }: WireResult): MoveResultRow {
  return {
    code,
    refusal: outcome.case === "refusal" ? Number(outcome.value) : null,
  };
}

function valid(move: MoveInput): boolean {
  return (
    typeof move?.code === "string" &&
    typeof move.requestKey === "string" &&
    typeof move.note === "string" &&
    [...move.note].length <= MAX_NOTE &&
    Number.isInteger(move.toState) &&
    Number.isInteger(move.reason) &&
    Number.isInteger(move.expectedVersion)
  );
}

const request = (move: MoveInput) => ({
  code: move.code,
  toState: move.toState,
  expectedVersion: BigInt(move.expectedVersion),
  reason: move.reason,
  note: move.note,
  requestKey: move.requestKey,
});

async function send(
  moves: MoveInput[],
  failure: MoveProblem,
  call: Parameters<typeof attempt<WireResult[]>>[1],
): Promise<MoveOutcome> {
  await enter("/parcels");
  if (!(await canEdit())) return { ok: false, problem: "forbidden" };
  if (
    !Array.isArray(moves) ||
    moves.length === 0 ||
    moves.length > MAX_MOVES ||
    !moves.every(valid)
  ) {
    return { ok: false, problem: "invalid" };
  }
  let timedOut = false;
  let words: string | undefined;
  const answer = await attempt("/parcels", async (clients) => {
    try {
      return await call(clients);
    } catch (err) {
      words = refusalText(err, "shipping");
      timedOut =
        err instanceof ConnectError && err.code === Code.DeadlineExceeded;
      throw err;
    }
  });
  revalidatePath("/", "layout");
  if (answer.ok) return { ok: true, results: answer.value.map(resultRow) };
  const problem =
    answer.code === "forbidden" ||
    answer.code === "invalid" ||
    (answer.code === "unavailable" && !timedOut)
      ? answer.code
      : failure;
  return { ok: false, problem, words };
}

export async function moveParcelAction(move: MoveInput): Promise<MoveOutcome> {
  return send([move], "uncertain", async ({ logistics }) => {
    const { result } = await logistics.moveParcel(request(move));
    return result ? [result] : [];
  });
}

export async function moveParcelsAction(
  moves: MoveInput[],
): Promise<MoveOutcome> {
  return send(moves, "partial", async ({ logistics }) => {
    const { results } = await logistics.moveParcels({
      moves: moves.map(request),
    });
    return results;
  });
}
