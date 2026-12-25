"use client";

import { PAYOUT_BANKS } from "@fe-platform/contract/views/payout-banks";
import { useAsyncAction } from "@fe-platform/ui";
import { useRef, useState } from "react";

import { formatPrice } from "@/components/ui/format";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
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

/** Error text for a payout amount, or null when it is a valid whole amount <= balance. */
export function validatePayoutAmount(
  value: string,
  balance: number,
): string | null {
  const amount = Number(value);
  if (value.trim() === "" || !Number.isFinite(amount) || amount <= 0) {
    return "Nhập số tiền lớn hơn 0.";
  }
  if (!Number.isInteger(amount)) return "Số tiền phải là số nguyên.";
  if (amount > balance) return "Số tiền vượt quá số dư khả dụng.";
  return null;
}

/**
 * "Rút tiền": opens a confirm Modal (amount defaults to the whole balance) that
 * asks for the bank account. Disabled with an explanation while the balance is 0.
 * After an attempt without an answer the fields keep its values and stay locked
 * until a retry succeeds: the first attempt may be booked even if a retry is
 * refused, and the same key returns that payout with its first bank details.
 * The Server Action revalidates /seller/wallet, so balance and ledger refresh.
 */
export function PayoutButton({
  sellerId,
  balance,
}: { sellerId: string; balance: number }) {
  const [open, setOpen] = useState(false);
  const [amount, setAmount] = useState(String(balance));
  const [bankCode, setBankCode] = useState("");
  const [accountNumber, setAccountNumber] = useState("");
  const [accountName, setAccountName] = useState("");
  const [error, setError] = useState("");
  const [unanswered, setUnanswered] = useState(false);
  const submissionKey = useRef("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const empty = balance <= 0 && !unanswered;
  const amountError = unanswered ? null : validatePayoutAmount(amount, balance);
  const invalid =
    amountError !== null ||
    bankDetailsError({ bankCode, accountNumber, accountName }) !== null;
  const locked = pending || unanswered;

  function show() {
    if (unanswered) {
      setOpen(true);
      return;
    }
    setAmount(String(balance));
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
      bankCode,
      accountNumber,
      accountName: accountName.trim(),
    };
    const ran = await run(() =>
      requestPayoutAction(sellerId, details, submissionKey.current).catch(
        () => NO_ANSWER,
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
      toast.error(res.error);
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
            Số dư bằng 0, chưa thể rút tiền.
          </p>
        )}
      </div>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title="Xác nhận rút tiền"
        description={`Số dư khả dụng: ${formatPrice(balance)}`}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Huỷ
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
            label="Số tiền (₫)"
            type="number"
            min={1}
            max={balance}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            error={amountError ?? undefined}
            disabled={locked}
          />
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
              (accountNumber && accountNumberError(accountNumber)) || undefined
            }
            disabled={locked}
          />
          <Input
            label="Tên chủ tài khoản"
            autoComplete="off"
            value={accountName}
            onChange={(e) => setAccountName(e.target.value)}
            error={(accountName && accountNameError(accountName)) || undefined}
            disabled={locked}
          />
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
