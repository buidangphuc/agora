import { formatDateTime } from "@fe-platform/contract/date-time";
import {
  ReturnReason,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  buyerCancelText,
  sellerCancelText,
} from "@fe-platform/contract/views/cancelReasons";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney, formatParts } from "@fe-platform/contract/views/money";
import {
  type UndoReader,
  type ViewUndo,
  lineText,
  undoBadge,
  undoFacts,
  undoSentence,
  undoTitle,
} from "@fe-platform/contract/views/undos";
import type React from "react";
import { type DescriptionItem, Descriptions } from "./Descriptions";
import { Tag, type TagColor } from "./Tag";

export interface UndoCardProps {
  undo: ViewUndo;
  reader: UndoReader;
  method: PaymentMethod;
  children?: React.ReactNode;
}

const tones: Partial<Record<UndoStage, TagColor>> = {
  [UndoStage.RETURN_WAITING_SELLER]: "warning",
  [UndoStage.REFUND_SCHEDULED]: "info",
  [UndoStage.RETURN_REJECTED]: "danger",
  [UndoStage.REFUND_BOOKING]: "info",
  [UndoStage.MONEY_ON_THE_WAY]: "info",
  [UndoStage.MONEY_STUCK]: "warning",
  [UndoStage.REFUND_REFUSED]: "info",
  [UndoStage.MONEY_PAID]: "success",
  [UndoStage.SELLER_OWES_CASH]: "warning",
  [UndoStage.SELLER_SAYS_PAID]: "info",
  [UndoStage.SELLER_OWES_RULED]: "warning",
  [UndoStage.UNDO_DONE]: "success",
  [UndoStage.IN_DISPUTE]: "warning",
};

export function toneOf(stage: UndoStage, reader: UndoReader): TagColor {
  const failed =
    stage === UndoStage.MONEY_STUCK || stage === UndoStage.REFUND_REFUSED;
  if (failed && reader === "staff") return "danger";
  return tones[stage] ?? "neutral";
}

function reasonOf(undo: ViewUndo, reader: UndoReader): string {
  if (undo.kind === UndoKind.CANCEL) {
    const text = reader === "buyer" ? buyerCancelText : sellerCancelText;
    return text(undo.cancelReason, "vi");
  }
  if (undo.kind === UndoKind.RETURN) {
    return labelOf("returnReason", ReturnReason[undo.returnReason]);
  }
  return "";
}

function amountOf(undo: ViewUndo): string {
  if (undo.partsUnknown) return "Chưa tính được";
  if (undo.money === 0 && undo.xu === 0) return "";
  const parts = formatParts(undo.money, undo.xu);
  return undo.estimated ? `${parts} (dự kiến)` : parts;
}

function rowsOf(undo: ViewUndo, reader: UndoReader): DescriptionItem[] {
  const reason = reasonOf(undo, reader);
  const amount = amountOf(undo);
  const rows: DescriptionItem[] = [];
  if (undo.lines.length > 0) {
    rows.push({
      key: "lines",
      label: "Sản phẩm",
      children: undo.lines.map((line) => (
        <span key={line.orderItemId} className="block break-words">
          {lineText(line)}
          {undo.undoId && `: ${formatMoney(line.goodsValue)}`}
        </span>
      )),
    });
  }
  if (reason || undo.returnNote) {
    rows.push({
      key: "reason",
      label: "Lý do",
      children: (
        <>
          {reason}
          {undo.returnNote && (
            <span className="block break-words">{undo.returnNote}</span>
          )}
        </>
      ),
    });
  }
  if (undo.asked > 0) {
    rows.push({
      key: "asked",
      label: "Yêu cầu",
      children: formatMoney(undo.asked),
    });
  }
  if (amount) rows.push({ key: "amount", label: "Hoàn", children: amount });
  if (undo.openedAt) {
    rows.push({
      key: "opened",
      label: "Gửi lúc",
      children: formatDateTime(undo.openedAt),
    });
  }
  if (undo.stageAt) {
    rows.push({
      key: "stage",
      label: "Trạng thái từ",
      children: formatDateTime(undo.stageAt),
    });
  }
  return rows;
}

export function UndoCard({ undo, reader, method, children }: UndoCardProps) {
  return (
    <div className="flex flex-col gap-2">
      <Descriptions
        title={undoTitle(undo)}
        extra={
          <Tag color={toneOf(undo.stage, reader)} data-testid="undo-badge">
            {undoBadge(undo.stage, "vi", reader)}
          </Tag>
        }
        items={rowsOf(undo, reader)}
      />
      <p data-testid="undo-sentence">{undoSentence(undo, reader, method)}</p>
      {undoFacts(undo, reader).map((fact) => (
        <p key={fact}>{fact}</p>
      ))}
      {children && (
        <div className="flex flex-col gap-2 sm:flex-row">{children}</div>
      )}
    </div>
  );
}
