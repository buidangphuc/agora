"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import NextLink from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { customerHref } from "@/domain/customer";
import { formatVnSeconds } from "@/domain/dateTime";
import { resolveDisputeAction } from "@/features/dispute/actions";
import {
  type DisputeAction,
  allowedDisputeActions,
  needsRuling,
} from "@/features/dispute/domain/allowedActions";
import type { DisputeRulingName, ViewDispute } from "@/lib/gateway/disputes";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";

export type DisputeFilter = "open" | "investigating" | "resolved" | "rejected";

const FILTERS: [DisputeFilter, string][] = (
  ["open", "investigating", "resolved", "rejected"] as const
).map((status) => [status, labelOf("disputeStatus", status)]);

const CONFIRM =
  "Xác nhận phán quyết người mua thắng? Yêu cầu trả hàng đang chờ hoặc bị từ chối sẽ được duyệt. Đơn đã thanh toán trực tuyến sẽ được hoàn tiền; với đơn COD, hệ thống không hoàn tiền. Nếu đơn còn yêu cầu khác đang chờ và giữ hết tiền hàng, hãy xử lý yêu cầu đó trước.";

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
}: {
  dispute: ViewDispute;
  detail: boolean;
  canDecide: boolean;
}) {
  const router = useRouter();
  const [note, setNote] = useState(dispute.resolution);
  const [ruling, setRuling] = useState<DisputeRulingName>("");
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const actions = canDecide ? allowedDisputeActions(dispute) : [];
  const withRuling = needsRuling(dispute);
  const noteId = `note-${dispute.id}${detail ? "-detail" : ""}`;
  const rulingId = `ruling-${dispute.id}${detail ? "-detail" : ""}`;
  const confirmId = `confirm-${dispute.id}${detail ? "-detail" : ""}`;

  async function send(action: DisputeAction) {
    const result = await run(() => {
      setError("");
      const sendRuling =
        action === "resolve" && withRuling && ruling !== ""
          ? ruling
          : undefined;
      return resolveDisputeAction({
        disputeId: dispute.id,
        status: TARGET[action],
        resolution: note,
        ...(sendRuling ? { ruling: sendRuling } : {}),
      });
    });
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      router.push(`/admin/disputes?dispute=${dispute.id}`);
    } else {
      setError(res.error);
      setConfirming(false);
    }
  }

  function onAction(action: DisputeAction) {
    setError("");
    if (action === "resolve" && withRuling) {
      if (ruling === "") {
        setError("Vui lòng chọn phán quyết.");
        return;
      }
      if (ruling === "BUYER_FAVOUR") {
        setConfirming(true);
        return;
      }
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
      {actions.length > 0 ? (
        <div className="mt-3 space-y-2">
          <div>
            <label htmlFor={noteId} className="block text-xs">
              Ghi chú xử lý
            </label>
            <textarea
              id={noteId}
              className="w-full rounded border p-1"
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </div>
          {withRuling && actions.includes("resolve") ? (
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
                  setConfirming(false);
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
          {confirming ? (
            <div
              role="alertdialog"
              aria-labelledby={confirmId}
              className="space-y-2"
            >
              <p id={confirmId}>{CONFIRM}</p>
              <div className="flex gap-2">
                <Button
                  size="xs"
                  disabled={pending}
                  onClick={() => void send("resolve")}
                >
                  Xác nhận
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  disabled={pending}
                  onClick={() => setConfirming(false)}
                >
                  Hủy
                </Button>
              </div>
            </div>
          ) : null}
          <div className="flex gap-2">
            {actions.map((a) => (
              <Button
                key={a}
                size="xs"
                variant={a === "reject" ? "outline" : undefined}
                disabled={pending}
                onClick={() => onAction(a)}
              >
                {LABEL[a]}
              </Button>
            ))}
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
}: {
  disputes: ViewDispute[];
  nextCursor: string;
  status: DisputeFilter;
  detail?: ViewDispute;
  canDecide: boolean;
}) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <h2 className="mb-3 text-lg font-semibold">Khiếu nại cần xử lý</h2>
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
