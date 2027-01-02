"use client";

import { type ViewUndoLine, lineText } from "@fe-platform/contract/views/undos";
import { Button } from "@fe-platform/ui/adapters/Button";
import { LineQuantityList } from "@fe-platform/ui/adapters/LineQuantityList";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import React, { useState } from "react";

export function GoodsBackDialog({
  lines,
  isRunning,
  error,
  onClose,
  onConfirm,
}: {
  lines: ViewUndoLine[];
  isRunning: boolean;
  error: string;
  onClose: () => void;
  onConfirm: (lines: { orderItemId: string; quantity: number }[]) => void;
}) {
  const [numbers, setNumbers] = useState<Record<string, number>>({});
  const complete = lines.every(
    (line) => numbers[line.orderItemId] !== undefined,
  );

  return (
    <Modal
      isOpen
      onClose={onClose}
      size="md"
      title="Bao nhiêu sản phẩm bán lại được?"
      description="Sản phẩm bán lại được sẽ được cộng vào kho nếu bạn còn bán sản phẩm đó. Bạn chỉ báo được một lần cho mỗi yêu cầu."
      footer={
        <>
          <Button variant="outline" disabled={isRunning} onClick={onClose}>
            Hủy
          </Button>
          <Button
            data-testid="goods-back-submit"
            isLoading={isRunning}
            disabled={!complete}
            onClick={() =>
              onConfirm(
                lines.map(({ orderItemId }) => ({
                  orderItemId,
                  quantity: numbers[orderItemId],
                })),
              )
            }
          >
            Xác nhận
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <LineQuantityList
          label="Sản phẩm bán lại được"
          lines={lines.map((line) => ({
            id: line.orderItemId,
            name: line.title || lineText(line),
            note: line.variantName || undefined,
            max: line.quantity,
            value: numbers[line.orderItemId] ?? null,
          }))}
          limitText={(max) => `Đã trả về ${max}`}
          disabled={isRunning}
          onChange={(id, value) =>
            setNumbers((before) => ({ ...before, [id]: value }))
          }
          onClear={(id) => setNumbers(({ [id]: _, ...others }) => others)}
        />
        <Button
          variant="outline"
          size="sm"
          data-testid="goods-back-none"
          disabled={isRunning}
          onClick={() =>
            setNumbers(
              Object.fromEntries(lines.map((line) => [line.orderItemId, 0])),
            )
          }
        >
          Không có sản phẩm nào bán lại được
        </Button>
        {error && (
          <p role="alert" className="text-sm text-danger">
            {error}
          </p>
        )}
      </div>
    </Modal>
  );
}
