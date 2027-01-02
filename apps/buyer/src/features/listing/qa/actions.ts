"use server";

import { errorText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { answerQuestion, askQuestion } from "@/lib/gateway/engagement";

export async function askQuestionAction(
  listingId: string,
  questionText: string,
): Promise<ActionResult> {
  try {
    await askQuestion(listingId, questionText.trim());
    revalidatePath(`/listing/${listingId}`);
    return ok();
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}

export async function answerQuestionAction(
  listingId: string,
  questionId: string,
  answerText: string,
  isShopReply = true,
): Promise<ActionResult> {
  try {
    await answerQuestion(questionId, answerText.trim(), isShopReply);
    revalidatePath(`/listing/${listingId}`);
    return ok();
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}
