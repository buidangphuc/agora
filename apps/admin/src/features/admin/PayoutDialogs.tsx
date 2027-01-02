"use client";

import { formatMoney } from "@fe-platform/ui";

import { CopyText } from "@/components/CopyText";
import { formatVnMinutes } from "@/domain/dateTime";
import type { PayoutRow } from "@/lib/gateway/payouts";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { payoutBankName } from "@fe-platform/contract/views/payout-banks";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";

export type PayoutStep = "approve" | "reject" | "pay" | "fail" | "returned";

const DIALOGS: Record<PayoutStep, { title: string; confirm: string }> = {
  approve: { title: "Duyệt yêu cầu rút tiền", confirm: "Xác nhận duyệt" },
  reject: { title: "Từ chối yêu cầu rút tiền", confirm: "Xác nhận từ chối" },
  pay: {
    title: "Ghi nhận đã chuyển tiền",
    confirm: "Xác nhận đã chuyển tiền",
  },
  fail: {
    title: "Ghi nhận chuyển không thành công",
    confirm: "Xác nhận không thành công",
  },
  returned: {
    title: "Ghi nhận ngân hàng trả lại tiền",
    confirm: "Xác nhận tiền đã trở lại",
  },
};

const REASONS = {
  reject: [
    PayoutRejectReason.WRONG_ACCOUNT,
    PayoutRejectReason.NOT_COVERED,
    PayoutRejectReason.UNDER_REVIEW,
    PayoutRejectReason.ON_REQUEST,
    PayoutRejectReason.OTHER,
  ].map((value) => ({
    value: String(value),
    label: labelOf("payoutRejectReason", PayoutRejectReason[value]),
  })),
  fail: [
    PayoutFailure.ACCOUNT_NOT_FOUND,
    PayoutFailure.ACCOUNT_CLOSED,
    PayoutFailure.NAME_MISMATCH,
    PayoutFailure.BANK_REFUSED,
    PayoutFailure.NOT_SENT,
  ].map((value) => ({
    value: String(value),
    label: labelOf("payoutFailure", PayoutFailure[value]),
  })),
};

const STOP =
  "Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công với lý do Agora đã dừng lệnh trước khi chuyển.";

function moneyText(payout: PayoutRow): string {
  return payout.accountErased
    ? "Người bán đã xóa tài khoản, nên số tiền về Agora và nằm ở mục Tiền trả về không có chủ."
    : "Số tiền trở lại ví của người bán. Người bán đọc được lý do này.";
}

function describe(step: PayoutStep, payout: PayoutRow): string {
  if (step === "approve") {
    return "Sau khi duyệt, hệ thống tạo mã chuyển khoản. Hãy chuyển tiền với mã đó ở mục Cần chuyển tiền.";
  }
  if (step === "pay") {
    return "Dán mã này vào nội dung chuyển khoản. Chỉ xác nhận sau khi đã chuyển tiền tới tài khoản này.";
  }
  return moneyText(payout);
}

function warningsOf(step: PayoutStep, payout: PayoutRow): string[] {
  if (step === "approve" && payout.sellerBanned) {
    return [
      "Tài khoản người bán đã bị khóa. Chỉ giải ngân khi đã quyết định trả số tiền này.",
    ];
  }
  if (step !== "pay") return [];
  const warnings: string[] = [];
  if (payout.accountErased) {
    warnings.push(
      "Tài khoản nhận tiền đã bị xóa. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công.",
    );
  }
  if (payout.sellerBanned) {
    warnings.push(
      "Tài khoản người bán đang bị khóa. Nếu chưa chuyển tiền và không muốn chuyển nữa, hãy chọn Chuyển không thành công.",
    );
  }
  if (payout.sellerBalance < 0) {
    warnings.push(
      `Ví của người bán đang âm ${formatMoney(-payout.sellerBalance)}. ${STOP}`,
    );
  } else if (payout.moneyShort) {
    warnings.push(
      `Số dư còn lại của người bán ít hơn số tiền đang bị giữ, vì có khoản hoàn hoặc phán quyết sau khi duyệt. ${STOP}`,
    );
  }
  return warnings;
}

const erasedOr = (payout: PayoutRow, text: string) =>
  payout.accountErased ? labelOf("erasedText", "ACCOUNT") : text;

function detailsOf(step: PayoutStep, payout: PayoutRow) {
  const amount = {
    key: "amount",
    label: "Số tiền",
    children: formatMoney(payout.amount),
  };
  if (step === "returned") {
    return [
      amount,
      {
        key: "paid",
        label: "Ngày chuyển",
        children: formatVnMinutes(payout.paidAt) || "—",
      },
      {
        key: "code",
        label: "Mã chuyển khoản",
        children: payout.transferCode,
      },
    ];
  }
  if (step !== "approve" && step !== "pay") return [];
  return [
    ...(step === "pay"
      ? [
          {
            key: "code",
            label: "Mã chuyển khoản",
            children: <CopyText text={payout.transferCode} />,
          },
        ]
      : []),
    amount,
    {
      key: "bank",
      label: "Ngân hàng",
      children: payoutBankName(payout.bankCode),
    },
    {
      key: "number",
      label: "Số tài khoản",
      children: erasedOr(payout, payout.accountNumber),
    },
    {
      key: "name",
      label: "Chủ tài khoản",
      children: erasedOr(payout, payout.accountName),
    },
  ];
}

export function PayoutDialog({
  step,
  payout,
  stale,
  reason,
  onReason,
  onClose,
  onConfirm,
}: {
  step: PayoutStep | null;
  payout: PayoutRow;
  stale: boolean;
  reason: string;
  onReason: (reason: string) => void;
  onClose: () => void;
  onConfirm: () => Promise<ConfirmResult>;
}) {
  const shown = step ?? "approve";
  const details = detailsOf(shown, payout);
  const needsReason = shown === "reject" || shown === "fail";
  return (
    <ConfirmDialog
      isOpen={step !== null}
      onClose={onClose}
      title={DIALOGS[shown].title}
      consequence={describe(shown, payout)}
      confirmText={
        shown === "approve" && payout.sellerBanned
          ? "Giải ngân cho người bị khóa"
          : DIALOGS[shown].confirm
      }
      tone={shown === "reject" ? "danger" : "normal"}
      disabled={stale || (needsReason && !reason)}
      onConfirm={onConfirm}
    >
      {warningsOf(shown, payout).map((warning) => (
        <Alert key={warning} type="warning" description={warning} />
      ))}
      {details.length ? <Descriptions column={1} items={details} /> : null}
      {needsReason ? (
        <RadioGroup
          legend="Lý do (người bán đọc đúng câu này)"
          options={REASONS[shown]}
          value={reason}
          onChange={onReason}
        />
      ) : null}
    </ConfirmDialog>
  );
}
