"use server";

export type ResolveReviewItemActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

export async function resolveReviewItemAction(
  _itemId: string,
  _verdict: "pass" | "fail",
  _reason: string,
): Promise<ResolveReviewItemActionResult> {
  throw new Error("not implemented: task 1.7 stub, implementer replaces");
}
