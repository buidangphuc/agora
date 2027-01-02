import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";

import { errorMetadata } from "@fe-platform/contract/errors";

import {
  Audience,
  type Card,
  ReviewRejectReason,
  Verdict,
} from "@fe-platform/contract/platform/eval/v1/eval_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export interface CardView {
  title: string;
  price: number;
  currency: string;
  imageUrl: string;
}

export interface BlindTaskView {
  taskId: string;
  question: string;
  answer: string;
  context: string;
  cards: CardView[];
}

export interface ReviewItemView {
  itemId: string;
  question: string;
  answer: string;
  cards: CardView[];
  createdAt: string;
}

export type VerdictName = "pass" | "fail";
export type AudienceName = "synthetic" | "real" | "both";

export type EvalFailure = { words?: string } & (
  | {
      status:
        | "unauthenticated"
        | "forbidden"
        | "not_found"
        | "failed_precondition"
        | "already_exists"
        | "unavailable";
    }
  | { status: "invalid"; field?: string }
);

export type NextTaskResult =
  | { status: "ok"; task: BlindTaskView | null; remaining: number }
  | EvalFailure;
export type SubmitLabelResult = { status: "ok" } | EvalFailure;
export type CreateBatchResult = { status: "ok"; batchId: string } | EvalFailure;
export type ListReviewItemsResult =
  | { status: "ok"; items: ReviewItemView[]; nextToken: string }
  | EvalFailure;
export type ResolveReviewItemResult = { status: "ok" } | EvalFailure;
export type CreateLabelerResult =
  | { status: "ok"; userId: string; oneTimePassword: string }
  | EvalFailure;

const PAGE_SIZE = 20;
const TIMEOUT_MS = 5000;

const VERDICTS: Record<VerdictName, Verdict> = {
  pass: Verdict.PASS,
  fail: Verdict.FAIL,
};

const AUDIENCES: Record<AudienceName, Audience> = {
  synthetic: Audience.SYNTHETIC,
  real: Audience.REAL,
  both: Audience.BOTH,
};

function failureOf(err: unknown): EvalFailure {
  if (!(err instanceof ConnectError)) return { status: "unavailable" };
  switch (err.code) {
    case Code.Unauthenticated:
      return { status: "unauthenticated" };
    case Code.PermissionDenied:
      return { status: "forbidden" };
    case Code.NotFound:
      return { status: "not_found" };
    case Code.FailedPrecondition:
      return { status: "failed_precondition" };
    case Code.AlreadyExists:
      return { status: "already_exists" };
    case Code.InvalidArgument: {
      const { field } = errorMetadata(err, "eval");
      return field ? { status: "invalid", field } : { status: "invalid" };
    }
    default:
      return { status: "unavailable" };
  }
}

function failure(err: unknown): EvalFailure {
  return { ...failureOf(err), words: wordsOf(err) };
}

function cardView(c: Card): CardView {
  return {
    title: c.title,
    price: Number(c.price),
    currency: c.currency,
    imageUrl: c.imageUrl,
  };
}

export async function nextTask(): Promise<NextTaskResult> {
  try {
    const { labeling } = makeClients(getToken());
    const res = await labeling.nextTask({}, { timeoutMs: TIMEOUT_MS });
    return {
      status: "ok",
      remaining: res.remaining,
      task: res.task
        ? {
            taskId: res.task.taskId,
            question: res.task.question,
            answer: res.task.answer,
            context: res.task.context,
            cards: res.task.cards.map(cardView),
          }
        : null,
    };
  } catch (err) {
    return failure(err);
  }
}

export async function submitLabel(input: {
  taskId: string;
  verdict: VerdictName;
  critique: string;
  editedAnswer: string;
}): Promise<SubmitLabelResult> {
  try {
    const { labeling } = makeClients(getToken());
    await labeling.submitLabel(
      {
        taskId: input.taskId,
        verdict: VERDICTS[input.verdict],
        critique: input.critique,
        editedAnswer: input.editedAnswer,
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok" };
  } catch (err) {
    return failure(err);
  }
}

export async function createBatch(input: {
  size: number;
  criterion: string;
  audience: AudienceName;
  features: string[];
  goldRatio: number;
  repeatRatio: number;
  doubleRatio: number;
}): Promise<CreateBatchResult> {
  try {
    const { evalAdmin } = makeClients(getToken());
    const res = await evalAdmin.createBatch(
      {
        size: input.size,
        criterion: input.criterion,
        audience: AUDIENCES[input.audience],
        features: input.features,
        goldRatio: input.goldRatio,
        repeatRatio: input.repeatRatio,
        doubleRatio: input.doubleRatio,
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok", batchId: res.batchId };
  } catch (err) {
    return failure(err);
  }
}

export async function listReviewItems(
  cursor: string,
): Promise<ListReviewItemsResult> {
  try {
    const { evalAdmin } = makeClients(getToken());
    const res = await evalAdmin.listReviewItems(
      { pageSize: PAGE_SIZE, pageToken: cursor },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextToken: res.nextPageToken,
      items: res.items.map((i) => ({
        itemId: i.itemId,
        question: i.question,
        answer: i.answer,
        cards: i.cards.map(cardView),
        createdAt: i.createdAt?.toDate().toISOString() ?? "",
      })),
    };
  } catch (err) {
    return failure(err);
  }
}

export async function resolveReviewItem(input: {
  itemId: string;
  verdict: VerdictName;
  reasonCode: ReviewRejectReason;
  reason: string;
}): Promise<ResolveReviewItemResult> {
  try {
    const { evalAdmin } = makeClients(getToken());
    await evalAdmin.resolveReviewItem(
      {
        itemId: input.itemId,
        verdict: VERDICTS[input.verdict],
        reasonCode: input.reasonCode,
        reason: input.reason,
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok" };
  } catch (err) {
    return failure(err);
  }
}

export async function createLabeler(input: {
  identifier: string;
}): Promise<CreateLabelerResult> {
  try {
    const { accountAdmin } = makeClients(getToken());
    const res = await accountAdmin.createLabeler(
      { identifier: input.identifier },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      userId: res.userId,
      oneTimePassword: res.oneTimePassword,
    };
  } catch (err) {
    return failure(err);
  }
}
