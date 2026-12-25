import { Timestamp } from "@bufbuild/protobuf";
import {
  Code,
  ConnectError,
  type ConnectRouter,
  type Interceptor,
  createRouterTransport,
} from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import {
  AddToCollectionResponse,
  AskQuestionResponse,
  CreateCollectionResponse,
  ListCollectionItemsResponse,
  ListCollectionsResponse,
  ListQuestionsByListingResponse,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

const wire = vi.hoisted(() => ({ transport: (_: unknown): unknown => ({}) }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: (options: unknown) => wire.transport(options),
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import {
  addToCollection,
  askQuestion,
  createCollection,
  listCollectionItems,
  listCollections,
  listQuestionsByListing,
} from "./engagement.js";

const at = Timestamp.fromDate(new Date("2026-10-14T05:00:00.000Z"));
const received: Record<string, unknown> = {};
let answerAsk: (listingId: string, text: string) => AskQuestionResponse;

beforeEach(() => {
  for (const key of Object.keys(received)) delete received[key];
  answerAsk = (listingId, questionText) =>
    new AskQuestionResponse({
      question: {
        id: "q9",
        listingId,
        userId: "u1",
        questionText,
        createdAt: at,
      },
    });
  const routes = ({ service }: ConnectRouter) => {
    service(EngagementService, {
      createCollection: (req) => {
        received.create = req.name;
        return new CreateCollectionResponse({
          collection: {
            id: "c9",
            userId: "u1",
            name: req.name,
            itemCount: 0n,
            createdAt: at,
          },
        });
      },
      listCollections: () =>
        new ListCollectionsResponse({
          collections: [
            {
              id: "c1",
              userId: "u1",
              name: "Mua sau",
              itemCount: 5n,
              createdAt: at,
            },
            { id: "c2", userId: "u1", name: "Quà tặng", itemCount: 1n },
          ],
        }),
      addToCollection: (req) => {
        received.add = [req.collectionId, req.listingId];
        return new AddToCollectionResponse();
      },
      listCollectionItems: (req) => {
        received.items = [
          req.collectionId,
          req.page?.cursor,
          req.page?.pageSize,
        ];
        return new ListCollectionItemsResponse({
          listingIds: ["l2", "l1"],
          page: { nextCursor: "24", total: 26n },
        });
      },
      listQuestionsByListing: (req) => {
        received.questions = req.listingId;
        return new ListQuestionsByListingResponse({
          questions: [
            {
              id: "q1",
              listingId: "l1",
              userId: "u1",
              questionText: "Còn hàng không?",
              createdAt: at,
              answers: [
                {
                  id: "a1",
                  questionId: "q1",
                  userId: "s1",
                  answerText: "Còn bạn nhé",
                  isShopReply: true,
                  createdAt: at,
                },
                {
                  id: "a2",
                  questionId: "q1",
                  userId: "u2",
                  answerText: "Mình mua rồi",
                  isShopReply: false,
                },
              ],
            },
          ],
        });
      },
      askQuestion: (req, context) => {
        received.ask = {
          listingId: req.listingId,
          questionText: req.questionText,
          authorization: context.requestHeader.get("authorization"),
        };
        return answerAsk(req.listingId, req.questionText);
      },
    });
  };
  wire.transport = (options) =>
    createRouterTransport(routes, {
      transport: options as { interceptors?: Interceptor[] },
    });
});

describe("collections over the generated contract", () => {
  it("createCollection reads a generated Collection", async () => {
    await expect(createCollection("  Quà tặng ")).resolves.toEqual({
      id: "c9",
      name: "Quà tặng",
      itemCount: 0,
      createdAt: "14/10/2026",
    });
    expect(received.create).toBe("Quà tặng");
  });

  it("maps collections, collection items and cursor", async () => {
    await expect(listCollections()).resolves.toEqual([
      { id: "c1", name: "Mua sau", itemCount: 5, createdAt: "14/10/2026" },
      { id: "c2", name: "Quà tặng", itemCount: 1, createdAt: "" },
    ]);
    await expect(listCollectionItems("c1", "24")).resolves.toEqual({
      ids: ["l2", "l1"],
      nextCursor: "24",
      total: 26,
    });
    expect(received.items).toEqual(["c1", "24", 24]);
  });

  it("addToCollection sends the collection id and the listing id in their own fields", async () => {
    await addToCollection("c1", "l1");
    expect(received.add).toEqual(["c1", "l1"]);
  });
});

describe("questions over the generated contract", () => {
  it("maps a question with a shop reply", async () => {
    await expect(listQuestionsByListing("l1")).resolves.toEqual([
      {
        id: "q1",
        listingId: "l1",
        userId: "u1",
        questionText: "Còn hàng không?",
        createdAt: "14/10/2026",
        answers: [
          {
            id: "a1",
            questionId: "q1",
            userId: "s1",
            answerText: "Còn bạn nhé",
            isShopReply: true,
            createdAt: "14/10/2026",
          },
          {
            id: "a2",
            questionId: "q1",
            userId: "u2",
            answerText: "Mình mua rồi",
            isShopReply: false,
            createdAt: "",
          },
        ],
      },
    ]);
    expect(received.questions).toBe("l1");
  });

  it("askQuestion sends the listing and the text with the session token and maps the question", async () => {
    await expect(askQuestion("l1", "Còn size M không?")).resolves.toEqual({
      id: "q9",
      listingId: "l1",
      userId: "u1",
      questionText: "Còn size M không?",
      createdAt: "14/10/2026",
      answers: [],
    });
    expect(received.ask).toEqual({
      listingId: "l1",
      questionText: "Còn size M không?",
      authorization: "bearer test-token",
    });
  });

  it("askQuestion fails when the answer holds no question", async () => {
    answerAsk = () => new AskQuestionResponse();
    await expect(askQuestion("l1", "Còn hàng không?")).rejects.toThrow(
      "ask question failed",
    );
  });

  it("askQuestion hands a refusal to the caller with its code", async () => {
    answerAsk = () => {
      throw new ConnectError("question is empty", Code.InvalidArgument);
    };
    await expect(askQuestion("l1", "")).rejects.toMatchObject({
      code: Code.InvalidArgument,
    });
  });
});
