import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ErrorInfo } from "@fe-platform/contract/errors";

import { makeClients } from "./client.js";
import {
  createBatch,
  createLabeler,
  listReviewItems,
  nextTask,
  resolveReviewItem,
  submitLabel,
} from "./eval.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

// Contract under test (implementer creates src/lib/gateway/eval.ts):
//   clients: makeClients(token) => { labeling, evalAdmin, accountAdmin }
//   nextTask() => { status: "ok"; task: BlindTaskView | null; remaining: number }
//     BlindTaskView = { taskId, question, answer, context: string;
//       cards: { title: string; price: number; currency: string; imageUrl: string }[] }
//   submitLabel({ taskId, verdict: "pass"|"fail", critique, editedAnswer }) => { status: "ok" } | failure
//   createBatch({ size, criterion, audience: "synthetic"|"real"|"both", features: string[],
//     goldRatio, repeatRatio, doubleRatio }) => { status: "ok"; batchId } | failure
//   listReviewItems(cursor) => { status: "ok"; items: { itemId, question, answer, cards, createdAt /* ISO */ }[];
//     nextToken: string } | failure   (page_size 20, page_token = cursor)
//   resolveReviewItem({ itemId, verdict, reasonCode, reason }) => { status: "ok" } | failure
//   createLabeler({ identifier }) => { status: "ok"; userId; oneTimePassword } | failure
//   failure = { status: "unauthenticated"|"forbidden"|"not_found"|"failed_precondition"
//     |"already_exists"|"unavailable" } | { status: "invalid"; field?: string }
//   An InvalidArgument whose ErrorInfo metadata has "field" names that field; any
//   other InvalidArgument names none.
//   Results never carry err.message.

const V_PASS = 1;
const V_FAIL = 2;

function stub(over: {
  nextTask?: ReturnType<typeof vi.fn>;
  submitLabel?: ReturnType<typeof vi.fn>;
  createBatch?: ReturnType<typeof vi.fn>;
  listReviewItems?: ReturnType<typeof vi.fn>;
  resolveReviewItem?: ReturnType<typeof vi.fn>;
  createLabeler?: ReturnType<typeof vi.fn>;
}) {
  const labeling = { nextTask: over.nextTask, submitLabel: over.submitLabel };
  const evalAdmin = {
    createBatch: over.createBatch,
    listReviewItems: over.listReviewItems,
    resolveReviewItem: over.resolveReviewItem,
  };
  const accountAdmin = { createLabeler: over.createLabeler };
  vi.mocked(makeClients).mockReturnValue({
    labeling,
    evalAdmin,
    accountAdmin,
  } as never);
  return {
    labeling: labeling as {
      [K in keyof typeof labeling]-?: NonNullable<(typeof labeling)[K]>;
    },
    evalAdmin: evalAdmin as {
      [K in keyof typeof evalAdmin]-?: NonNullable<(typeof evalAdmin)[K]>;
    },
    accountAdmin: accountAdmin as {
      [K in keyof typeof accountAdmin]-?: NonNullable<(typeof accountAdmin)[K]>;
    },
  };
}

const reject = (code: Code, msg = "upstream 10.0.0.7:50067 detail") =>
  vi.fn().mockRejectedValue(new ConnectError(msg, code));

const refusedOn = (field: string) =>
  vi
    .fn()
    .mockRejectedValue(
      new ConnectError("refused", Code.InvalidArgument, undefined, [
        new ErrorInfo({ domain: "eval", reason: "X", metadata: { field } }),
      ]),
    );

const batchInput = {
  size: 50,
  criterion: "helpfulness",
  audience: "synthetic" as const,
  features: ["search"],
  goldRatio: 0.1,
  repeatRatio: 0.2,
  doubleRatio: 0.3,
};

beforeEach(() => vi.clearAllMocks());

describe("createBatch gateway wrapper", () => {
  it("maps a field-level invalid argument to the field (Eval admin UI: The gateway reports a field error)", async () => {
    stub({ createBatch: refusedOn("size") });
    const res = await createBatch({ ...batchInput, size: 0 });
    expect(res).toEqual({ status: "invalid", field: "size" });
  });

  it("maps another named field too (Eval admin UI: The gateway reports a field error)", async () => {
    stub({
      createBatch: refusedOn("gold_ratio"),
    });
    const res = await createBatch({ ...batchInput, goldRatio: 0.9 });
    expect(res).toEqual({ status: "invalid", field: "gold_ratio" });
  });

  it.each([
    "no eligible traces",
    "no eligible traces: audience synthetic is empty",
    "size: must be 1..500",
    "",
  ])(
    "names no field without metadata, whatever the message %j (Eval admin UI: No eligible traces shows the general message)",
    async (msg) => {
      stub({ createBatch: reject(Code.InvalidArgument, msg) });
      const res = await createBatch(batchInput);
      expect(res).toEqual({ status: "invalid" });
      expect((res as { field?: string }).field).toBeUndefined();
    },
  );

  it("sends typed fields and returns the batch id (Eval admin UI: The gateway reports a field error)", async () => {
    const s = stub({
      createBatch: vi.fn().mockResolvedValue({ batchId: "b1" }),
    });
    const res = await createBatch(batchInput);
    expect(res).toEqual({ status: "ok", batchId: "b1" });
    const [req] = s.evalAdmin.createBatch.mock.calls[0];
    expect(req).toMatchObject({
      size: 50,
      criterion: "helpfulness",
      features: ["search"],
      goldRatio: 0.1,
      repeatRatio: 0.2,
      doubleRatio: 0.3,
    });
    expect(req.audience).toBe(1);
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unavailable, "unavailable"],
    [Code.DeadlineExceeded, "unavailable"],
  ])(
    "maps code %s to %s without leaking the message (Eval admin UI: No eligible traces shows the general message)",
    async (code, status) => {
      stub({ createBatch: reject(code) });
      const res = await createBatch(batchInput);
      expect(res).toEqual({ status });
      expect(JSON.stringify(res)).not.toContain("10.0.0.7");
    },
  );

  it("maps a non-Connect throw to unavailable (Eval admin UI: No eligible traces shows the general message)", async () => {
    stub({ createBatch: vi.fn().mockRejectedValue(new Error("boom")) });
    expect(await createBatch(batchInput)).toEqual({ status: "unavailable" });
  });
});

describe("createLabeler gateway wrapper", () => {
  it("returns the one-time password on success (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    const s = stub({
      createLabeler: vi.fn().mockResolvedValue({
        userId: "u9",
        oneTimePassword: "abcDEF123_-xyz4567890A",
      }),
    });
    const res = await createLabeler({ identifier: "lab@example.com" });
    expect(res).toEqual({
      status: "ok",
      userId: "u9",
      oneTimePassword: "abcDEF123_-xyz4567890A",
    });
    expect(s.accountAdmin.createLabeler.mock.calls[0][0]).toMatchObject({
      identifier: "lab@example.com",
    });
  });

  it("maps invalid argument naming identifier to a field error with no password (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    stub({ createLabeler: refusedOn("identifier") });
    const res = await createLabeler({ identifier: "x" });
    expect(res).toEqual({ status: "invalid", field: "identifier" });
    expect(JSON.stringify(res)).not.toMatch(/password/i);
  });

  it("maps unavailable to unavailable with no password (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    stub({ createLabeler: reject(Code.Unavailable) });
    const res = await createLabeler({ identifier: "lab@example.com" });
    expect(res).toEqual({ status: "unavailable" });
  });

  it.each([
    [Code.AlreadyExists, "already_exists"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unauthenticated, "unauthenticated"],
  ])(
    "maps code %s to %s (Eval admin UI: A gateway field error or outage is shown without a password)",
    async (code, status) => {
      stub({ createLabeler: reject(code) });
      expect(await createLabeler({ identifier: "lab@example.com" })).toEqual({
        status,
      });
    },
  );
});

describe("nextTask gateway wrapper", () => {
  it("maps the blind task and drops nothing the view needs (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    stub({
      nextTask: vi.fn().mockResolvedValue({
        task: {
          taskId: "t1",
          question: "q",
          answer: "a",
          context: "ctx",
          cards: [
            { title: "Nhà", price: 1500n, currency: "VND", imageUrl: "u" },
          ],
        },
        remaining: 4,
      }),
    });
    const res = await nextTask();
    expect(res).toEqual({
      status: "ok",
      remaining: 4,
      task: {
        taskId: "t1",
        question: "q",
        answer: "a",
        context: "ctx",
        cards: [{ title: "Nhà", price: 1500, currency: "VND", imageUrl: "u" }],
      },
    });
  });

  it("returns a null task for an empty queue (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    stub({ nextTask: vi.fn().mockResolvedValue({ remaining: 0 }) });
    expect(await nextTask()).toEqual({
      status: "ok",
      task: null,
      remaining: 0,
    });
  });

  it.each([
    [Code.PermissionDenied, "forbidden"],
    [Code.Unauthenticated, "unauthenticated"],
    [Code.Unavailable, "unavailable"],
  ])(
    "maps code %s to %s (Eval admin UI: A gateway field error or outage is shown without a password)",
    async (code, status) => {
      stub({ nextTask: reject(code) });
      expect(await nextTask()).toEqual({ status });
    },
  );
});

describe("submitLabel gateway wrapper", () => {
  it("sends pass and fail verdicts as enum values (Eval admin UI: The gateway reports a field error)", async () => {
    const s = stub({ submitLabel: vi.fn().mockResolvedValue({}) });
    expect(
      await submitLabel({
        taskId: "t1",
        verdict: "pass",
        critique: "",
        editedAnswer: "",
      }),
    ).toEqual({ status: "ok" });
    await submitLabel({
      taskId: "t1",
      verdict: "fail",
      critique: "bad",
      editedAnswer: "fixed",
    });
    expect(s.labeling.submitLabel.mock.calls[0][0]).toMatchObject({
      taskId: "t1",
      verdict: V_PASS,
    });
    expect(s.labeling.submitLabel.mock.calls[1][0]).toMatchObject({
      taskId: "t1",
      verdict: V_FAIL,
      critique: "bad",
      editedAnswer: "fixed",
    });
  });

  it.each([
    [Code.NotFound, "not_found"],
    [Code.FailedPrecondition, "failed_precondition"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unavailable, "unavailable"],
  ])(
    "maps code %s to %s (Eval admin UI: The gateway reports a field error)",
    async (code, status) => {
      stub({ submitLabel: reject(code) });
      expect(
        await submitLabel({
          taskId: "t1",
          verdict: "pass",
          critique: "",
          editedAnswer: "",
        }),
      ).toEqual({ status });
    },
  );

  it("maps a named invalid field (Eval admin UI: The gateway reports a field error)", async () => {
    stub({ submitLabel: refusedOn("critique") });
    expect(
      await submitLabel({
        taskId: "t1",
        verdict: "fail",
        critique: "",
        editedAnswer: "",
      }),
    ).toEqual({ status: "invalid", field: "critique" });
  });
});

describe("listReviewItems / resolveReviewItem gateway wrappers", () => {
  it("forwards page size 20 and the token and maps items (Eval admin UI: The gateway reports a field error)", async () => {
    const s = stub({
      listReviewItems: vi.fn().mockResolvedValue({
        items: [
          {
            itemId: "i1",
            question: "q",
            answer: "a",
            cards: [{ title: "T", price: 5n, currency: "VND", imageUrl: "" }],
            createdAt: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
          },
        ],
        nextPageToken: "n2",
      }),
    });
    const res = await listReviewItems("p1");
    const [req, opts] = s.evalAdmin.listReviewItems.mock.calls[0];
    expect(req).toMatchObject({ pageSize: 20, pageToken: "p1" });
    expect(opts).toMatchObject({ timeoutMs: 5000 });
    expect(res).toEqual({
      status: "ok",
      nextToken: "n2",
      items: [
        {
          itemId: "i1",
          question: "q",
          answer: "a",
          cards: [{ title: "T", price: 5, currency: "VND", imageUrl: "" }],
          createdAt: "2026-12-01T00:00:00.000Z",
        },
      ],
    });
  });

  it.each([
    [Code.PermissionDenied, "forbidden"],
    [Code.Unavailable, "unavailable"],
  ])(
    "list maps code %s to %s (Eval admin UI: The gateway reports a field error)",
    async (code, status) => {
      stub({ listReviewItems: reject(code) });
      expect(await listReviewItems("")).toEqual({ status });
    },
  );

  it("resolve sends verdict and reason (Eval admin UI: The gateway reports a field error)", async () => {
    const s = stub({ resolveReviewItem: vi.fn().mockResolvedValue({}) });
    expect(
      await resolveReviewItem({
        itemId: "i1",
        verdict: "fail",
        reasonCode: 1,
        reason: "r",
      }),
    ).toEqual({ status: "ok" });
    expect(s.evalAdmin.resolveReviewItem.mock.calls[0][0]).toMatchObject({
      itemId: "i1",
      verdict: V_FAIL,
      reason: "r",
    });
  });

  it("resolving twice maps FailedPrecondition (Eval admin UI: The gateway reports a field error)", async () => {
    stub({ resolveReviewItem: reject(Code.FailedPrecondition) });
    expect(
      await resolveReviewItem({
        itemId: "i1",
        verdict: "pass",
        reasonCode: 0,
        reason: "",
      }),
    ).toEqual({ status: "failed_precondition" });
  });

  it("resolve names the invalid field (Eval admin UI: The gateway reports a field error)", async () => {
    stub({
      resolveReviewItem: refusedOn("reason"),
    });
    expect(
      await resolveReviewItem({
        itemId: "i1",
        verdict: "fail",
        reasonCode: 1,
        reason: "",
      }),
    ).toEqual({ status: "invalid", field: "reason" });
  });
});
