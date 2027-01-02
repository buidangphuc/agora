"use client";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useRef, useState } from "react";

import { moveParcelAction, moveParcelsAction } from "./actions";
import {
  MAX_NOTE,
  type MoveInput,
  type MoveProblem,
  type MoveResultRow,
  type ParcelRef,
  REASONS,
  isFinalState,
  needsReason,
  newRequestKey,
} from "./domain/moves";
import { moveText, reasonText, refusalText } from "./domain/words";

const PROBLEM_TEXT: Record<MoveProblem, string> = {
  forbidden: NO_PERMISSION,
  invalid: "Yêu cầu không hợp lệ",
  unavailable: "Chưa chuyển được, vui lòng thử lại",
  uncertain:
    "Kiện có thể đã được chuyển. Bấm thử lại để gửi lại đúng yêu cầu này.",
  partial:
    "Một số kiện có thể đã được chuyển. Hãy kiểm tra lại trước khi thử lại.",
};

export function MoveDialog({
  parcels,
  to,
  from,
  bulk,
  onClose,
}: {
  parcels: ParcelRef[];
  to: number;
  from?: number;
  bulk?: boolean;
  onClose: () => void;
}) {
  const [targets] = useState(() => parcels);
  const newKeys = () => targets.map(newRequestKey);
  const [keys, setKeys] = useState(newKeys);
  const [reason, setReason] = useState(0);
  const [note, setNote] = useState("");
  const [reasonError, setReasonError] = useState("");
  const [problem, setProblem] = useState<MoveProblem>();
  const [words, setWords] = useState<string>();
  const [results, setResults] = useState<MoveResultRow[]>();
  const sent = useRef(false);
  const { isRunning, run } = useAsyncAction();
  const many = bulk ?? targets.length > 1;
  const title = moveText(to, from);

  function edit() {
    if (!sent.current) return;
    sent.current = false;
    setKeys(newKeys());
    setProblem(undefined);
  }

  async function submit() {
    if (needsReason(to) && !reason) {
      setReasonError("Cần chọn lý do");
      return;
    }
    const moves: MoveInput[] = targets.map((parcel, i) => ({
      code: parcel.code,
      toState: to,
      expectedVersion: parcel.version,
      reason,
      note,
      requestKey: keys[i],
    }));
    sent.current = true;
    setProblem(undefined);
    setWords(undefined);
    const ran = await run(() =>
      many ? moveParcelsAction(moves) : moveParcelAction(moves[0]),
    );
    if (!ran.ok) setProblem(many ? "partial" : "uncertain");
    else if (ran.value.ok) setResults(ran.value.results);
    else {
      setProblem(ran.value.problem);
      setWords(ran.value.words);
    }
  }

  return (
    <Modal
      isOpen
      onClose={onClose}
      title={`${title} (${targets.length} kiện)`}
      description={
        isFinalState(to)
          ? "Đây là trạng thái cuối, không hoàn tác được."
          : "Kiểm tra trước khi chuyển trạng thái."
      }
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Đóng
          </Button>
          {results ? null : (
            <Button onClick={submit} isLoading={isRunning}>
              {problem ? "Thử lại" : "Xác nhận"}
            </Button>
          )}
        </>
      }
    >
      {results ? (
        <ul className="space-y-1 text-sm">
          {results.map((result) => (
            <li key={result.code}>
              {result.code}:{" "}
              {result.refusal === null
                ? "Đã chuyển"
                : refusalText(result.refusal)}
            </li>
          ))}
        </ul>
      ) : (
        <div className="space-y-4">
          {needsReason(to) ? (
            <Select
              label="Lý do"
              required
              disabled={isRunning}
              placeholder="Chọn lý do"
              options={REASONS.map((value) => ({
                value: String(value),
                label: reasonText(value),
              }))}
              value={reason ? String(reason) : ""}
              error={reasonError}
              onChange={(event) => {
                edit();
                setReasonError("");
                setReason(Number(event.target.value));
              }}
            />
          ) : null}
          <Input
            label="Ghi chú"
            maxLength={MAX_NOTE}
            disabled={isRunning}
            value={note}
            onChange={(event) => {
              edit();
              setNote(event.target.value);
            }}
          />
          {problem ? (
            <Alert type="error" description={words ?? PROBLEM_TEXT[problem]} />
          ) : null}
        </div>
      )}
    </Modal>
  );
}
