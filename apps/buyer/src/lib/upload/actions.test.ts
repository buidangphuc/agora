import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  CreatePictureUploadRequest,
  PicturePurpose,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

import { makeClients } from "@/lib/gateway/client";

import { createPictureUploadAction } from "./actions";

vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getToken: vi.fn(() => "t") }));

const createPictureUpload = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    engagement: { createPictureUpload },
  } as never);
});

describe("createPictureUploadAction", () => {
  it.each([
    ["REVIEW", PicturePurpose.REVIEW],
    ["DISPUTE_EVIDENCE", PicturePurpose.DISPUTE_EVIDENCE],
  ] as const)("asks for an address of %s", async (purpose, wire) => {
    createPictureUpload.mockResolvedValue({ uploadUrl: "u", key: "k" });
    const res = await createPictureUploadAction({
      purpose,
      contentType: "image/png",
      size: 3,
    });
    expect(res).toEqual({ ok: true, data: { url: "u", key: "k" } });
    const [req] = createPictureUpload.mock.calls[0];
    expect(req).toEqual(
      new CreatePictureUploadRequest({
        purpose: wire,
        contentType: "image/png",
        sizeBytes: 3n,
      }),
    );
  });

  it("never forwards the server text of a failure", async () => {
    createPictureUpload.mockRejectedValue(
      new ConnectError("secret-upstream", Code.Unavailable),
    );
    const res = await createPictureUploadAction({
      purpose: "REVIEW",
      contentType: "image/png",
      size: 3,
    });
    expect(res.ok).toBe(false);
    expect(JSON.stringify(res)).not.toContain("secret-upstream");
  });
});
