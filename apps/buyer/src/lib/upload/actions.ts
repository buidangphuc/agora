"use server";

import {
  CreatePictureUploadRequest,
  PicturePurpose,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { errorText } from "@fe-platform/contract/views/refusals";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { makeClients } from "@/lib/gateway/client";
import { getToken } from "@/lib/gateway/session";

export type PicturePurposeName = "REVIEW" | "DISPUTE_EVIDENCE";

const TIMEOUT_MS = 5000;

export async function createPictureUploadAction(input: {
  purpose: PicturePurposeName;
  contentType: string;
  size: number;
}): Promise<ActionResult<{ url: string; key: string }>> {
  try {
    const res = await makeClients(getToken()).engagement.createPictureUpload(
      new CreatePictureUploadRequest({
        purpose: PicturePurpose[input.purpose],
        contentType: input.contentType,
        sizeBytes: BigInt(input.size),
      }),
      { timeoutMs: TIMEOUT_MS },
    );
    return ok({ url: res.uploadUrl, key: res.key });
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}
