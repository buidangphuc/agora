"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import NextLink from "next/link";
import { useRouter } from "next/navigation";
import { type ReactNode, useEffect, useRef, useState } from "react";

import { customerHref } from "@/domain/customer";
import { formatVnSeconds } from "@/domain/dateTime";
import { resolveDisputeAction } from "@/features/dispute/actions";
import {
  type DisputeAction,
  allowedDisputeActions,
} from "@/features/dispute/domain/allowedActions";
import {
  awardError,
  isWholeAward,
  parseAward,
} from "@/features/dispute/domain/award";
import { ageText } from "@/features/undos/domain/queues";
import type { DisputeRulingName, ViewDispute } from "@/lib/gateway/disputes";
import { formatMoney } from "@fe-platform/contract/views/money";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export type DisputeFilter = "open" | "investigating" | "resolved" | "rejected";

const FILTERS: [DisputeFilter, string][] = (
  ["open", "investigating", "resolved", "rejected"] as const
).map((status) => [status, labelOf("disputeStatus", status)]);

const WHOLE =
  " Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết.";

const confirmText = (awarded: number, dispute: ViewDispute) =>
  `Xác nhận người mua thắng và được nhận ${formatMoney(awarded)}? Đơn trả trực tuyến sẽ được hoàn tiền. Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua xác nhận.${isWholeAward(awarded, dispute) ? WHOLE : ""}`;

const REFUSE_TEXT =
  "Từ chối khiếu nại này? Khiếu nại sẽ đóng và người mua đọc được ghi chú xử lý.";

const SELLER_WINS_TEXT =
  "Xác nhận người bán thắng? Khiếu nại sẽ đóng và người mua không được nhận thêm tiền.";

const LABEL: Record<DisputeAction, string> = {
  investigate: "Bắt đầu điều tra",
  note: "Cập nhật ghi chú",
  resolve: "Giải quyết",
  reject: "Từ chối",
};

const TARGET = {
  investigate: "INVESTIGATING",
  note: "INVESTIGATING",
  resolve: "RESOLVED",
  reject: "REJECTED",
} as const;

function isSafeUrl(u: string): boolean {
  try {
    const p = new URL(u).protocol;
    return p === "http:" || p === "https:";
  } catch {
    return false;
  }
}

function Party({ id, linked }: { id: string; linked: boolean }) {
  return linked ? <Link href={customerHref(id)}>{id}</Link> : <>{id}</>;
}

function DisputeCard({
  dispute,
  detail,
  canDecide,
  now,
  card,
  settled = false,
}: {
  dispute: ViewDispute;
  detail: boolean;
  canDecide: boolean;
  now: number;
  card?: ReactNode;
  settled?: boolean;
}) {
  const router = useRouter();
  const [note, setNote] = useState(dispute.resolution);
  const [ruling, setRuling] = useState<DisputeRulingName>("");
  const [amount, setAmount] = useState(String(dispute.awardLimit));
  const [confirming, setConfirming] = useState<"resolve" | "reject" | null>(
    null,
  );
  const dialogRef = useRef<HTMLDivElement>(null);
  const openerRef = useRef<HTMLElement | null>(null);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const actions = canDecide ? allowedDisputeActions(dispute, settled) : [];
  const waiting =
    dispute.status === "OPEN" || dispute.status === "INVESTIGATING";
  const awarded = dispute.awardFixed
    ? dispute.awardLimit
    : parseAward(amount, dispute.awardLimit);
  const noteId = `note-${dispute.id}${detail ? "-detail" : ""}`;
  const rulingId = `ruling-${dispute.id}${detail ? "-detail" : ""}`;
  const confirmId = `confirm-${dispute.id}${detail ? "-detail" : ""}`;
  const noteHelpId = `${noteId}-help`;
  const amountId = `amount-${dispute.id}`;
  const amountHelpId = `${amountId}-help`;

  useEffect(() => {
    if (confirming) dialogRef.current?.focus();
  }, [confirming]);

  function question() {
    if (confirming === "reject") return REFUSE_TEXT;
    if (ruling === "SELLER_FAVOUR") return SELLER_WINS_TEXT;
    return awarded === null ? "" : confirmText(awarded, dispute);
  }

  function cancel() {
    setConfirming(null);
    openerRef.current?.focus();
  }

  async function send(action: DisputeAction) {
    const result = await run(() => {
      setError("");
      const sendRuling =
        action === "resolve" && ruling !== "" ? ruling : undefined;
      return resolveDisputeAction({
        disputeId: dispute.id,
        status: TARGET[action],
        resolution: note,
        ...(sendRuling ? { ruling: sendRuling } : {}),
        awardedValue: sendRuling === "BUYER_FAVOUR" ? (awarded ?? 0) : 0,
      });
    });
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      router.push(`/admin/disputes?dispute=${dispute.id}`);
    } else {
      setError(res.error);
      setConfirming(null);
    }
  }

  function onAction(action: DisputeAction, opener: HTMLElement) {
    setError("");
    openerRef.current = opener;
    setConfirming(null);
    if (action === "resolve") {
      if (ruling === "") {
        setError("Vui lòng chọn phán quyết.");
        return;
      }
      if (ruling === "BUYER_FAVOUR" && awarded === null) {
        setError(awardError(dispute.awardLimit));
        return;
      }
    }
    if (action === "resolve" || action === "reject") {
      setConfirming(action);
      return;
    }
    void send(action);
  }

  return (
    <li className="rounded border p-3 text-sm">
      <div className="flex flex-wrap gap-x-4 gap-y-1">
        <span>Đơn: {dispute.orderId}</span>
        <span>
          Người khiếu nại: <Party id={dispute.claimantId} linked={detail} />
        </span>
        <span>
          Bên bị khiếu nại: <Party id={dispute.defendantId} linked={detail} />
        </span>
        <span>{formatVnSeconds(dispute.createdAt)}</span>
        {waiting ? (
          <span>{`Chờ ${ageText(dispute.createdAt, now)}`}</span>
        ) : null}
        {detail ? (
          <span>{`Trạng thái: ${labelOf("disputeStatus", dispute.status)}`}</span>
        ) : (
          <span>{labelOf("disputeStatus", dispute.status)}</span>
        )}
        {dispute.ruling ? (
          <span>{labelOf("disputeRuling", dispute.ruling)}</span>
        ) : null}
      </div>
      <p className="mt-2">{dispute.reason}</p>
      {dispute.resolution ? (
        <p className="mt-1 text-text-secondary">{dispute.resolution}</p>
      ) : null}
      {dispute.evidenceUrls.length > 0 ? (
        <ul className="mt-2 space-y-1">
          {dispute.evidenceUrls.map((u) => (
            <li key={u}>
              {isSafeUrl(u) ? (
                <a href={u} target="_blank" rel="noopener noreferrer">
                  {u}
                </a>
              ) : (
                <span>{u}</span>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      {card ? <div className="mt-3">{card}</div> : null}
      {actions.length > 0 ? (
        <div className="mt-3 space-y-2">
          {settled ? (
            <p>Người mua đã xác nhận nhận tiền. Chỉ còn việc đóng khiếu nại.</p>
          ) : null}
          <div>
            <label htmlFor={noteId} className="block text-xs">
              Ghi chú xử lý
            </label>
            <textarea
              id={noteId}
              aria-describedby={noteHelpId}
              className="w-full rounded border p-1"
              value={note}
              onChange={(e) => {
                setNote(e.target.value);
                setConfirming(null);
              }}
            />
            <p id={noteHelpId} className="text-xs text-text-secondary">
              Người mua đọc được ghi chú này.
            </p>
          </div>
          {detail && actions.includes("resolve") ? (
            <div>
              <label htmlFor={rulingId} className="block text-xs">
                Phán quyết
              </label>
              <select
                id={rulingId}
                className="rounded border p-1"
                value={ruling}
                onChange={(e) => {
                  setRuling(e.target.value as DisputeRulingName);
                  setConfirming(null);
                }}
              >
                <option value="">Chọn phán quyết</option>
                <option value="BUYER_FAVOUR">
                  {labelOf("disputeRuling", "BUYER_FAVOUR")}
                </option>
                <option value="SELLER_FAVOUR">
                  {labelOf("disputeRuling", "SELLER_FAVOUR")}
                </option>
              </select>
            </div>
          ) : null}
          {detail &&
          actions.includes("resolve") &&
          ruling === "BUYER_FAVOUR" ? (
            dispute.awardFixed ? (
              <p>{`Số tiền người mua được nhận: ${formatMoney(dispute.awardLimit)}`}</p>
            ) : (
              <div>
                <label htmlFor={amountId} className="block text-xs">
                  Số tiền người mua được nhận
                </label>
                <input
                  id={amountId}
                  inputMode="numeric"
                  aria-describedby={amountHelpId}
                  className="rounded border p-1"
                  value={amount}
                  onChange={(e) => {
                    setAmount(e.target.value);
                    setConfirming(null);
                  }}
                />
                <p id={amountHelpId} className="text-xs text-text-secondary">
                  {`Gồm tiền và xu, nhiều nhất ${formatMoney(dispute.awardLimit)}.`}
                </p>
              </div>
            )
          ) : null}
          {confirming ? (
            <div
              ref={dialogRef}
              tabIndex={-1}
              role="alertdialog"
              aria-labelledby={confirmId}
              className="space-y-2"
            >
              <p id={confirmId}>{question()}</p>
              <div className="flex gap-2">
                <Button
                  size="xs"
                  disabled={pending}
                  onClick={() => void send(confirming)}
                >
                  Xác nhận
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  disabled={pending}
                  onClick={cancel}
                >
                  Hủy
                </Button>
              </div>
            </div>
          ) : null}
          <div className="flex gap-2">
            {actions.map((a) =>
              a === "resolve" && !detail ? (
                <Link key={a} href={`/admin/disputes?dispute=${dispute.id}`}>
                  {LABEL[a]}
                </Link>
              ) : (
                <Button
                  key={a}
                  size="xs"
                  variant={a === "reject" ? "outline" : undefined}
                  disabled={pending}
                  onClick={(e) => onAction(a, e.currentTarget)}
                >
                  {LABEL[a]}
                </Button>
              ),
            )}
          </div>
        </div>
      ) : null}
      {error ? (
        <p role="alert" className="mt-2 text-danger">
          {error}
        </p>
      ) : null}
    </li>
  );
}

export function DisputeCasesPanel({
  disputes,
  nextCursor,
  status,
  detail,
  canDecide,
  now,
  card,
  settled,
}: {
  disputes: ViewDispute[];
  nextCursor: string;
  status: DisputeFilter;
  detail?: ViewDispute;
  canDecide: boolean;
  now: number;
  card?: ReactNode;
  settled?: boolean;
}) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <div className="mb-3">
        <PageHeader app="work" title="Khiếu nại cần xử lý" />
      </div>
      <div className="flex gap-3 text-sm">
        <span className="text-text-secondary">Trạng thái</span>
        {FILTERS.map(([s, label]) => (
          <NextLink
            key={s}
            href={`/admin/disputes?status=${s}`}
            aria-current={s === status ? "true" : undefined}
            className={s === status ? "font-semibold" : "text-text-secondary"}
          >
            {label}
          </NextLink>
        ))}
      </div>
      {detail ? (
        <ul className="mt-4">
          <DisputeCard
            key={`detail-${detail.id}-${detail.status}`}
            dispute={detail}
            detail
            canDecide={canDecide}
            now={now}
            card={card}
            settled={settled}
          />
        </ul>
      ) : null}
      {disputes.length === 0 ? (
        detail ? null : (
          <p className="mt-4 text-sm text-text-secondary">
            Không có khiếu nại nào
          </p>
        )
      ) : (
        <ul className="mt-4 space-y-3">
          {disputes.map((d) => (
            <DisputeCard
              key={`${d.id}-${d.status}`}
              dispute={d}
              detail={false}
              canDecide={canDecide}
              now={now}
            />
          ))}
        </ul>
      )}
      {nextCursor ? (
        <span className="mt-4 inline-block text-sm text-text-secondary">
          <Link
            href={`/admin/disputes?status=${status}&cursor=${encodeURIComponent(nextCursor)}`}
            variant="subtle"
          >
            Trang sau
          </Link>
        </span>
      ) : null}
    </div>
  );
}
