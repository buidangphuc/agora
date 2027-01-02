import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  CaseCloseReason,
  GoodwillReason,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { moderateListingAction } from "@/features/admin/moderationActions";
import { resolveReferralRewardAction } from "@/features/admin/referralRewardActions";
import { resolveReviewItemAction } from "@/features/admin/reviewItemActions";
import { createBatchAction } from "@/features/eval/batchActions";
import { CRITERIA, FEATURES } from "@/features/eval/batchLists";
import { submitLabelAction } from "@/features/eval/labelActions";
import { setShopSuspensionAction } from "@/features/shops/actions";
import { makeClients } from "@/lib/gateway/client";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { AdjustmentReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { loginAction } from "@/features/auth/actions";
import { changePasswordAction } from "@/features/auth/changePasswordActions";
import { createCampaignAction } from "@/features/campaigns/actions";
import { createAdjustmentAction } from "@/features/finance/adjustmentActions";
import { deleteVoucherAction } from "@/features/vouchers/actions";

import { resolveDisputeAction } from "@/features/dispute/actions";
import { createGoodwillRefundAction } from "@/features/finance/goodwillActions";
import { handOverOrderAction } from "@/features/orders/actions";
import {
  closeDisputeHoldAction,
  retryUndoBookingAction,
} from "@/features/undos/actions";

import { resolveCodFlagAction } from "./codFlagActions";
import { reviewKycAction } from "./kycActions";
import { approvePayoutAction } from "./payoutActions";
import { retryRefundAction } from "./refundActions";
import { setUserStatusAction } from "./userActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("next/headers", () => ({
  cookies: vi.fn(),
  headers: () => new Headers(),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({
    id: "a1",
    name: "root",
    scopes: [
      "payment.refund",
      "order.edit",
      "payout.decide",
      "refund.decide",
      "cod_flag.decide",
      "wallet.adjust",
      "eval.admin",
      "eval.label",
      "shop.suspend",
      "moderation.decide",
      "referral.decide",
      "kyc.decide",
      "user.set_status",
      "voucher.edit",
      "campaign.edit",
      "dispute.view",
      "dispute.decide",
    ],
  }),
  getToken: () => "test-token",
}));

interface RefusalRow {
  domain: string;
  reason: string;
  code: keyof typeof Code;
  audience: string[];
  metadata?: Record<string, string>;
}

const table: RefusalRow[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../contracts/testdata/refusal-reasons.json"),
    "utf8",
  ),
);
const planted: RefusalRow[] = [
  {
    domain: "order",
    reason: "DISPUTE_HOLD_NOT_CLOSABLE",
    code: "FailedPrecondition",
    audience: ["admin"],
  },
  {
    domain: "engagement",
    reason: "AWARD_INVALID",
    code: "InvalidArgument",
    audience: ["admin"],
    metadata: { award_limit: "150000", award_fixed: "false" },
  },
];
const sent = table.filter((row) => row.audience.includes("admin"));
const rows = [
  ...sent,
  ...planted.filter((p) => !sent.some((row) => row.reason === p.reason)),
];

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({
      reason: row.reason,
      domain: row.domain,
      metadata: row.metadata,
    }),
  ]);

async function payoutText(err: ConnectError) {
  const resolvePayout = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    payment: { resolvePayout },
  } as never);
  const res = await approvePayoutAction("p1");
  return res.ok ? "" : res.error;
}

async function adjustmentText(err: ConnectError) {
  const createAdjustment = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    payment: { createAdjustment },
  } as never);
  const res = await createAdjustmentAction(
    {
      key: "retry-key-0001",
      sellerId: "s1",
      amount: -1000,
      reason: AdjustmentReason.WRONG_BOOKING,
      expectedBalance: 0,
      batchId: "sale:o1",
    },
    "o1",
  );
  return res.ok ? "" : res.error;
}

async function refundText(err: ConnectError) {
  const resolveProviderRefund = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    payment: { resolveProviderRefund },
  } as never);
  const res = await retryRefundAction("r1");
  return res.ok ? "" : res.error;
}

async function flagText(err: ConnectError) {
  const resolveSellerCodFlag = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    order: { resolveSellerCodFlag },
  } as never);
  const res = await resolveCodFlagAction("f1", "DISMISSED", "ghi chú");
  return res.ok ? "" : res.error;
}

async function goodwillText(err: ConnectError) {
  const createGoodwillRefund = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    order: { createGoodwillRefund },
  } as never);
  const res = await createGoodwillRefundAction(
    "o1",
    "id-1",
    1000,
    0,
    GoodwillReason.LATE_DELIVERY,
    "x",
    "seller",
  );
  return res.ok ? "" : res.error;
}

async function retryText(err: ConnectError) {
  const retryUndoBooking = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    order: { retryUndoBooking },
  } as never);
  const res = await retryUndoBookingAction("u1");
  return res.ok ? "" : res.error;
}

async function handOverText(err: ConnectError) {
  const updateOrderStatus = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    order: { updateOrderStatus },
  } as never);
  const res = await handOverOrderAction("o1");
  return res.ok ? "" : res.error;
}

async function passwordText(err: ConnectError) {
  const changePassword = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    auth: { changePassword },
  } as never);
  const res = await changePasswordAction({
    oldPassword: "old-pw",
    newPassword: "new-pw",
    confirmPassword: "new-pw",
  });
  return res.ok ? "" : (res.fieldErrors?.oldPassword ?? res.error);
}

async function kycText(err: ConnectError) {
  const reviewKyc = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    verification: { reviewKyc },
  } as never);
  const form = new FormData();
  form.set("submissionId", "k1");
  form.set("decision", "approve");
  const res = await reviewKycAction(form);
  return res.ok ? "" : res.error;
}

async function loginText(err: ConnectError) {
  const login = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({ auth: { login } } as never);
  const form = new FormData();
  form.set("identifier", "root");
  form.set("password", "pw");
  const res = await loginAction({ ok: false }, form);
  return res.error ?? "";
}

async function statusText(err: ConnectError) {
  const setUserStatus = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    accountAdmin: { setUserStatus },
  } as never);
  const form = new FormData();
  form.set("userId", "u-1");
  form.set("status", "banned");
  form.set("reason", String(UserStatusReason.FRAUD));
  const res = await setUserStatusAction(form);
  return res.ok ? "" : res.error;
}

async function voucherText(err: ConnectError) {
  const deleteVoucher = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    voucher: { deleteVoucher },
  } as never);
  const res = await deleteVoucherAction("v1");
  return res.ok ? "" : res.error;
}

async function campaignText(err: ConnectError) {
  const createCampaign = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    flashSale: { createCampaign },
  } as never);
  const res = await createCampaignAction(
    {
      listingId: "l-1",
      variantId: "",
      salePrice: "99000",
      stockCap: "50",
      perBuyerLimit: "",
      startsAt: "2099-11-01T08:00",
      endsAt: "2099-11-01T12:00",
    },
    "retry-key-0001",
  );
  return res.ok ? "" : res.error;
}

async function closeHoldText(err: ConnectError) {
  const listOrderDisputes = vi.fn().mockResolvedValue({ disputes: [] });
  const closeDisputeHold = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    engagement: { listOrderDisputes },
    order: { closeDisputeHold },
  } as never);
  const res = await closeDisputeHoldAction(
    "o1",
    "r1",
    CaseCloseReason.AGREED,
    "ghi chú",
  );
  return res.ok ? "" : res.error;
}

async function resolveText(err: ConnectError) {
  const resolveDispute = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    engagement: { resolveDispute },
  } as never);
  const res = await resolveDisputeAction({
    disputeId: "d1",
    status: "RESOLVED",
    resolution: "x",
    ruling: "BUYER_FAVOUR",
    awardedValue: 160000,
  });
  return res.ok ? "" : res.error;
}

async function batchText(err: ConnectError) {
  const createBatch = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    evalAdmin: { createBatch },
  } as never);
  const res = await createBatchAction({
    size: 10,
    criterion: CRITERIA[0][0],
    audience: "both",
    features: [FEATURES[0][0]],
    goldRatio: 0,
    repeatRatio: 0,
    doubleRatio: 0,
  });
  return res.ok ? "" : res.error;
}

async function labelText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    labeling: {
      submitLabel: vi.fn().mockRejectedValue(err),
      nextTask: vi.fn().mockResolvedValue({ remaining: 0 }),
    },
  } as never);
  const res = await submitLabelAction({
    taskId: "t1",
    verdict: "pass",
    critique: "",
    editedAnswer: "",
  });
  return res.ok ? "" : res.error;
}

async function reviewItemText(err: ConnectError) {
  const resolveReviewItem = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    evalAdmin: { resolveReviewItem },
  } as never);
  const res = await resolveReviewItemAction("i1", "pass", 0, "");
  return res.ok ? res.message : res.error;
}

async function suspendText(err: ConnectError) {
  const setShopSuspension = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    shop: { setShopSuspension },
  } as never);
  const res = await setShopSuspensionAction("s1", false, 0, "");
  return res.ok ? "" : res.error;
}

async function moderateText(err: ConnectError) {
  const moderateListing = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    listing: { moderateListing },
  } as never);
  const res = await moderateListingAction(
    "l1",
    "approve",
    ModerationReason.UNSPECIFIED,
    "",
  );
  return res.ok ? "" : res.error;
}

async function rewardText(err: ConnectError) {
  const resolveHeldReward = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    referral: { resolveHeldReward },
  } as never);
  const res = await resolveReferralRewardAction("r1", "VOID", "ghi chú");
  return res.ok ? "" : res.error;
}

const shownBy: Record<string, (err: ConnectError) => Promise<string>> = {
  eval: batchText,
  shop: suspendText,
  listing: moderateText,
  referral: rewardText,
  "eval/CRITIQUE_LENGTH": labelText,
  "eval/CRITIQUE_REQUIRED": labelText,
  "eval/VERDICT_REQUIRED": labelText,
  "eval/EDITED_ANSWER_LENGTH": labelText,
  "eval/TASK_ANSWERED": labelText,
  "eval/REJECT_NOTE_LENGTH": reviewItemText,
  "eval/REJECT_NOTE_REQUIRED": reviewItemText,
  "eval/REJECT_REASON_NOT_ALLOWED": reviewItemText,
  "eval/REJECT_REASON_REQUIRED": reviewItemText,
  "eval/REVIEW_ITEM_RESOLVED": reviewItemText,
  payment: payoutText,
  order: flagText,
  "order/CANCEL_ORDER_INSTEAD": goodwillText,
  "order/DISPUTE_HOLD_NOT_CLOSABLE": closeHoldText,
  engagement: resolveText,
  "order/ORDER_NOT_REFUNDABLE": goodwillText,
  "order/REFUND_ABOVE_REST": goodwillText,
  "order/REFUND_ID_TAKEN": goodwillText,
  "order/SHIP_FROM_UNKNOWN": handOverText,
  "order/UNDO_NOT_REPEATABLE": retryText,
  identity: passwordText,
  "identity/ACCOUNT_LOCKED": loginText,
  "identity.platform": statusText,
  verification: kycText,
  "promotion.platform": voucherText,
  "promotion.platform/LISTING_UNAVAILABLE": campaignText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons the services send to an admin", () => {
  it("come from domains that have a handler", () => {
    for (const domain of new Set(rows.map((row) => row.domain))) {
      expect(shownBy[domain], domain).toBeDefined();
    }
  });

  it("payment/PAYOUT_NOT_BOOKED", async () => {
    const row = rows.find((r) => r.reason === "PAYOUT_NOT_BOOKED");
    expect(row).toBeDefined();
    expect(await payoutText(refused(row as RefusalRow))).toBe(
      "Yêu cầu rút tiền này chưa được ghi sổ. Hãy báo kỹ thuật.",
    );
  });

  it.each(rows)("$reason has its own text", async (row) => {
    const shown =
      shownBy[`${row.domain}/${row.reason}`] ??
      (row.reason.startsWith("REFUND_")
        ? refundText
        : row.reason.startsWith("ADJUSTMENT_")
          ? adjustmentText
          : shownBy[row.domain]);
    const text = await shown(refused(row));
    const unknown = await shown(
      refused({
        ...row,
        reason: "NEW",
        code: row.reason === "ACCOUNT_LOCKED" ? "Internal" : row.code,
      }),
    );
    expect(text).not.toBe("");
    expect(text).not.toBe(unknown);
    expect(text).not.toContain("raw server text");
  });
});
