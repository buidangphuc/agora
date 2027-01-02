"use client";

import { unstable_rethrow } from "next/navigation";

import type { ViewPayoutAccount } from "@/lib/gateway/payment";
import {
  PAYOUT_BANKS,
  payoutBankName,
} from "@fe-platform/contract/views/payout-banks";
import { formatMoney, useAsyncAction } from "@fe-platform/ui";
import { useRef, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { LinkButton } from "./LinkButton";
import { requestPayoutAction } from "./actions";
import {
  type PayoutResult,
  accountNameError,
  accountNumberError,
  bankDetailsError,
} from "./domain/payout";

const VERIFY_REQUIRED = "Cần xác minh danh tính để rút tiền";
const NO_ANSWER: PayoutResult = {
  ok: false,
  error: "Chưa nhận được kết quả, vui lòng gửi lại.",
  unanswered: true,
};

/** Error text for a payout amount, or null when it is a valid whole amount <= withdrawable. */
export function validatePayoutAmount(
  value: string,
  withdrawable: number,
): string | null {
  const amount = Number(value);
  if (value.trim() === "" || !Number.isFinite(amount) || amount <= 0) {
    return "Nhập số tiền lớn hơn 0.";
  }
  if (!Number.isInteger(amount)) return "Số tiền phải là số nguyên.";
  if (amount > withdrawable) return "Số tiền vượt quá số tiền có thể rút.";
  return null;
}

/**
 * "Rút tiền": opens a confirm Modal (amount defaults to all that can be paid out) that
 * asks for the bank account, offering the one of the last payout. Disabled with an explanation while nothing can be paid out.
 * After an attempt without an answer the fields keep its values and stay locked
 * until a retry succeeds: the first attempt may be booked even if a retry is
 * refused, and the same key returns that payout with its first bank details.
 * The Server Action revalidates /seller/wallet, so balance and ledger refresh.
 */
export function PayoutButton({
  sellerId,
  withdrawable,
  lastAccount = null,
}: {
  sellerId: string;
  withdrawable: number;
  lastAccount?: ViewPayoutAccount | null;
}) {
  const [open, setOpen] = useState(false);
  const [amount, setAmount] = useState(String(withdrawable));
  const [bankCode, setBankCode] = useState("");
  const [accountNumber, setAccountNumber] = useState("");
  const [accountName, setAccountName] = useState("");
  const [another, setAnother] = useState(false);
  const [error, setError] = useState("");
  const [unanswered, setUnanswered] = useState(false);
  const submissionKey = useRef("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const empty = withdrawable <= 0 && !unanswered;
  const amountError = unanswered
    ? null
    : validatePayoutAmount(amount, withdrawable);
  const saved = another ? null : lastAccount;
  const invalid =
    amountError !== null ||
    (!saved &&
      bankDetailsError({ bankCode, accountNumber, accountName }) !== null);
  const locked = pending || unanswered;

  function show() {
    if (unanswered) {
      setOpen(true);
      return;
    }
    setAmount(String(withdrawable));
    setError("");
    submissionKey.current = crypto.randomUUID();
    setOpen(true);
  }

  function close() {
    if (pending) return;
    setOpen(false);
  }

  async function confirmPayout() {
    if (invalid) return;
    setError("");
    const details = {
      amount: Number(amount),
      ...(saved
        ? { fromPayoutId: saved.payoutId }
        : {
            bankCode,
            accountNumber,
            accountName: accountName.trim(),
          }),
    };
    const ran = await run(() =>
      requestPayoutAction(sellerId, details, submissionKey.current).catch(
        (thrown) => {
          unstable_rethrow(thrown);
          return NO_ANSWER;
        },
      ),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setUnanswered(false);
      submissionKey.current = "";
      setOpen(false);
      toast.success("Đã tạo lệnh rút tiền");
    } else {
      if (res.unanswered) setUnanswered(true);
      setError(res.error);
    }
  }

  return (
    <>
      <div className="flex flex-col items-start gap-1.5 sm:items-end">
        <Button variant="primary" disabled={empty} onClick={show}>
          Rút tiền
        </Button>
        {empty && (
          <p className="text-xs text-text-secondary">
            Chưa có số tiền có thể rút.
          </p>
        )}
      </div>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title="Xác nhận rút tiền"
        description={`Có thể rút: ${formatMoney(withdrawable)}`}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Hủy
            </Button>
            <Button
              onClick={confirmPayout}
              isLoading={pending}
              disabled={invalid}
            >
              Xác nhận rút tiền
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Input
            label="Số tiền (đ)"
            type="number"
            min={1}
            max={withdrawable}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            error={amountError ?? undefined}
            disabled={locked}
          />
          {lastAccount && (
            <RadioGroup
              legend="Tài khoản nhận tiền"
              value={another ? "other" : "last"}
              onChange={(value) => setAnother(value === "other")}
              disabled={locked}
              options={[
                {
                  value: "last",
                  label: `${payoutBankName(lastAccount.bankCode)} ${lastAccount.accountNumber}`,
                  description: lastAccount.accountName,
                },
                { value: "other", label: "Tài khoản khác" },
              ]}
            />
          )}
          {!saved && (
            <>
              <Select
                label="Ngân hàng"
                placeholder="Chọn ngân hàng"
                options={PAYOUT_BANKS}
                value={bankCode}
                onChange={(e) => setBankCode(e.target.value)}
                disabled={locked}
              />
              <Input
                label="Số tài khoản"
                inputMode="numeric"
                autoComplete="off"
                value={accountNumber}
                onChange={(e) => setAccountNumber(e.target.value)}
                error={
                  (accountNumber && accountNumberError(accountNumber)) ||
                  undefined
                }
                disabled={locked}
              />
              <Input
                label="Tên chủ tài khoản"
                autoComplete="off"
                value={accountName}
                onChange={(e) => setAccountName(e.target.value)}
                error={
                  (accountName && accountNameError(accountName)) || undefined
                }
                disabled={locked}
              />
            </>
          )}
          {unanswered && !pending && (
            <Alert
              type="info"
              description="Lần gửi trước chưa có kết quả nên thông tin được giữ nguyên. Gửi lại sẽ không tạo thêm lệnh rút tiền."
            />
          )}
          {error && (
            <Alert
              type="error"
              description={error}
              action={
                error === VERIFY_REQUIRED ? (
                  <LinkButton href="/seller/verification" size="sm">
                    Xác minh ngay
                  </LinkButton>
                ) : undefined
              }
            />
          )}
        </div>
      </Modal>
    </>
  );
}
