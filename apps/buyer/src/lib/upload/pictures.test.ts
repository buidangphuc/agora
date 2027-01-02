import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubXhr } from "@/test/xhr";

import { createPictureUploadAction } from "./actions";
import { UploadRefused, uploadPicture } from "./pictures";

vi.mock("./actions", () => ({ createPictureUploadAction: vi.fn() }));

const file = new File(["abc"], "a.png", { type: "image/png" });
const grant = {
  ok: true as const,
  data: { url: "http://store.test/review-pictures/k1?sig=1", key: "k1" },
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(createPictureUploadAction).mockResolvedValue(grant);
});
afterEach(() => vi.unstubAllGlobals());

describe("uploadPicture", () => {
  it("puts the file with its type and If-None-Match and answers the key", async () => {
    const xhr = stubXhr(200);
    await expect(uploadPicture("REVIEW", file, () => {})).resolves.toBe("k1");
    expect(createPictureUploadAction).toHaveBeenCalledWith({
      purpose: "REVIEW",
      contentType: "image/png",
      size: 3,
    });
    const [put] = xhr.sent;
    expect(put.method).toBe("PUT");
    expect(put.url).toBe(grant.data.url);
    expect(put.headers).toEqual({
      "Content-Type": "image/png",
      "If-None-Match": "*",
    });
    expect(put.body).toBe(file);
  });

  it("reports the percent sent", async () => {
    const xhr = stubXhr("hold");
    const seen: number[] = [];
    const done = uploadPicture("REVIEW", file, (p) => seen.push(p));
    await vi.waitFor(() => expect(xhr.sent).toHaveLength(1));
    const [put] = xhr.sent;
    put.upload.onprogress?.({
      lengthComputable: true,
      loaded: 1,
      total: 3,
    } as ProgressEvent);
    put.status = 200;
    put.onload?.();
    await done;
    expect(seen).toEqual([33]);
  });

  it.each([412, 403, "error" as const])(
    "fails when the store answers %s",
    async (answer) => {
      stubXhr(answer);
      await expect(uploadPicture("REVIEW", file, () => {})).rejects.toThrow();
    },
  );

  it("gives the words of a refused grant and puts nothing", async () => {
    const xhr = stubXhr();
    vi.mocked(createPictureUploadAction).mockResolvedValue({
      ok: false,
      error: "Chỉ nhận ảnh JPEG, PNG hoặc WebP.",
    });
    await expect(uploadPicture("REVIEW", file, () => {})).rejects.toEqual(
      new UploadRefused("Chỉ nhận ảnh JPEG, PNG hoặc WebP."),
    );
    expect(xhr.sent).toHaveLength(0);
  });
});
