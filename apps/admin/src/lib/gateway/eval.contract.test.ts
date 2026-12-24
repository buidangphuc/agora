import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { EvalAdminService } from "@fe-platform/contract/platform/eval/v1/eval_connect";
import {
  type ListReviewItemsRequest,
  ListReviewItemsResponse,
} from "@fe-platform/contract/platform/eval/v1/eval_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { listReviewItems } from "./eval.js";

it("listReviewItems reads a generated response", async () => {
  const requests: ListReviewItemsRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(EvalAdminService, {
      listReviewItems: (req) => {
        requests.push(req);
        return new ListReviewItemsResponse({
          items: [
            {
              itemId: "i1",
              question: "Tai nghe nào tốt?",
              answer: "Bạn thử mẫu A",
              cards: [
                {
                  title: "Tai nghe A",
                  price: 990000n,
                  currency: "VND",
                  imageUrl: "https://img.test/a.png",
                },
              ],
              createdAt: Timestamp.fromDate(
                new Date("2026-10-14T05:00:00.000Z"),
              ),
            },
            { itemId: "i2", question: "Có freeship không?", answer: "Có" },
          ],
          nextPageToken: "20",
        });
      },
    });
  });

  await expect(listReviewItems("p1")).resolves.toEqual({
    status: "ok",
    nextToken: "20",
    items: [
      {
        itemId: "i1",
        question: "Tai nghe nào tốt?",
        answer: "Bạn thử mẫu A",
        cards: [
          {
            title: "Tai nghe A",
            price: 990000,
            currency: "VND",
            imageUrl: "https://img.test/a.png",
          },
        ],
        createdAt: "2026-10-14T05:00:00.000Z",
      },
      {
        itemId: "i2",
        question: "Có freeship không?",
        answer: "Có",
        cards: [],
        createdAt: "",
      },
    ],
  });
  expect(requests.map((r) => r.toJson())).toEqual([
    { pageSize: 20, pageToken: "p1" },
  ]);
});
