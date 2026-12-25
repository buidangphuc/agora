import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { SearchService } from "@fe-platform/contract/platform/search/v1/search_connect";
import {
  ListSavedSearchesResponse,
  SaveSearchResponse,
  SavedSearch,
} from "@fe-platform/contract/platform/search/v1/search_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { listSavedSearches, saveSearch } from "./search.js";

it("saveSearch then listSavedSearches", async () => {
  const stored: SavedSearch[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(SearchService, {
      saveSearch: (req) => {
        const savedSearch = new SavedSearch({
          id: "ss1",
          query: req.query,
          filtersJson: req.filtersJson,
          createdAt: Timestamp.fromDate(new Date("2026-10-14T05:00:00.000Z")),
        });
        stored.push(savedSearch);
        return new SaveSearchResponse({ savedSearch });
      },
      listSavedSearches: () =>
        new ListSavedSearchesResponse({ savedSearches: stored }),
    });
  });

  const view = {
    id: "ss1",
    query: "zsaved1",
    filtersJson: '{"minRating":4}',
    createdAt: "14/10/2026",
  };
  await expect(saveSearch("zsaved1", '{"minRating":4}')).resolves.toEqual(view);
  expect(stored.map((s) => s.query)).toEqual(["zsaved1"]);
  await expect(listSavedSearches()).resolves.toEqual([view]);
});
