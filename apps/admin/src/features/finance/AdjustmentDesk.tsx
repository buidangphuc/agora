"use client";

import {
  type ReactNode,
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import { formatVnMinutes } from "@/domain/dateTime";
import type {
  AdjustmentInput,
  AdjustmentRow,
  ReconciliationItemRef,
} from "@/lib/gateway/adjustments";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { walletMoney } from "@/components/walletMoney";
import {
  createAdjustmentAction,
  furtherItemsAction,
  walletNowAction,
} from "./adjustmentActions";
import {
  type AdjustmentTarget,
  type Direction,
  MAX_FURTHER_ITEMS,
  amountOf,
  correctedText,
  defaultsOf,
  hasFurtherItems,
  itemText,
  reasonOf,
  reasonText,
  ruleText,
  sameItem,
} from "./domain/adjustment";
import { ledgerTypeLabel } from "./domain/ledgerLabels";

const NO_ANSWER =
  "Chưa nhận được kết quả. Hãy bấm Gửi lại ngay trên biểu mẫu này để không ghi hai lần. Nếu đã đóng, hãy xem Điều chỉnh ví của người bán này trước khi ghi lại.";
const SURPLUS = "Phần nhiều hơn khoản nợ sẽ nằm trong ví của người bán.";
const TWICE =
  "Nếu khoản chuyển này đã có trong danh sách, hãy đóng biểu mẫu. Hệ thống không nhận ra một khoản được ghi hai lần.";

const TITLES = {
  line: "Điều chỉnh ví",
  item: "Điều chỉnh ví",
  repaid: "Ghi nhận trả nợ",
  written_off: "Xóa nợ",
};
const CONFIRMS = {
  line: "Xác nhận điều chỉnh",
  item: "Xác nhận điều chỉnh",
  repaid: "Xác nhận đã nhận tiền",
  written_off: "Xác nhận xóa nợ",
};
const DIRECTIONS = [
  { value: "add", label: "Cộng vào ví" },
  { value: "take", label: "Trừ khỏi ví" },
];

const Desk = createContext<((target: AdjustmentTarget) => void) | null>(null);

export function AdjustmentButton({
  target,
  children,
  disabled,
  describedBy,
}: {
  target: AdjustmentTarget;
  children: ReactNode;
  disabled?: boolean;
  describedBy?: string;
}) {
  const open = useContext(Desk);
  return (
    <Button
      type="button"
      variant="secondary"
      size="sm"
      disabled={disabled}
      aria-describedby={describedBy}
      onClick={() => open?.(target)}
    >
      {children}
    </Button>
  );
}

export function AdjustmentDesk({ children }: { children: ReactNode }) {
  const [opened, setOpened] = useState<{
    target: AdjustmentTarget;
    key: string;
  } | null>(null);
  return (
    <Desk.Provider
      value={(target) =>
        setOpened({ target, key: globalThis.crypto.randomUUID() })
      }
    >
      {children}
      {opened ? (
        <CorrectionDialog
          key={opened.key}
          target={opened.target}
          id={opened.key}
          onClose={() => setOpened(null)}
        />
      ) : null}
    </Desk.Provider>
  );
}

function ItemList({
  title,
  items,
}: {
  title: string;
  items: ReconciliationItemRef[];
}) {
  return (
    <div>
      <p>{title}</p>
      <ul className="list-disc pl-5">
        {items.map((item) => (
          <li key={itemText(item)} className="break-all">
            {itemText(item)}
          </li>
        ))}
      </ul>
    </div>
  );
}

function Latest({ corrections }: { corrections: AdjustmentRow[] }) {
  return (
    <div>
      <p className="font-medium">Các điều chỉnh gần đây của người bán này</p>
      {corrections.length ? (
        <ul className="list-disc pl-5">
          {corrections.map((row) => (
            <li key={row.id} className="break-all">
              {formatVnMinutes(row.createdAt)} · {walletMoney(row.amount)} ·{" "}
              {reasonText(row.reason)} · Sửa cho: {correctedText(row)}
            </li>
          ))}
        </ul>
      ) : (
        <p>Chưa có điều chỉnh nào.</p>
      )}
    </div>
  );
}

function Facts({ target }: { target: AdjustmentTarget }) {
  if (target.kind === "line") {
    return (
      <div className="break-all">
        <p>Loại: {ledgerTypeLabel(target.type)}</p>
        <p>Số tiền của dòng: {walletMoney(target.amount)}</p>
        <p>Bút toán: {target.batchId}</p>
        <p>Số tiền điền sẵn lấy lại cả bút toán này.</p>
      </div>
    );
  }
  if (target.kind === "item") {
    return (
      <div className="break-all">
        <p>Quy tắc: {ruleText(target.item.rule)}</p>
        <p>Mã: {target.item.subjectId}</p>
        <p>Đơn hàng: {target.orderId || "—"}</p>
      </div>
    );
  }
  return (
    <div>
      {target.debt > 0 ? <p>Khoản nợ: {walletMoney(target.debt)}</p> : null}
      {target.kind === "repaid" ? <p>{SURPLUS}</p> : null}
    </div>
  );
}

function CorrectionDialog({
  target,
  id,
  onClose,
}: {
  target: AdjustmentTarget;
  id: string;
  onClose: () => void;
}) {
  const defaults = defaultsOf(target);
  const signed = target.kind === "line" || target.kind === "item";
  const order = "orderId" in target ? target.orderId : "";
  const furtherWanted = hasFurtherItems(target);
  const amountId = useId();
  const directionError = useId();
  const furtherError = useId();

  const [step, setStep] = useState<"fields" | "confirm" | "settled">("fields");
  const [direction, setDirection] = useState<Direction>(defaults.direction);
  const [typed, setTyped] = useState(defaults.amount);
  const [ticked, setTicked] = useState<ReconciliationItemRef[]>([]);
  const [errors, setErrors] = useState({
    direction: "",
    amount: "",
    further: "",
  });
  const [error, setError] = useState("");
  const [unanswered, setUnanswered] = useState(false);
  const [refusedBalance, setRefusedBalance] = useState(false);
  const [balance, setBalance] = useState(target.balance);
  const [corrections, setCorrections] = useState<AdjustmentRow[] | null>(null);
  const [readFailed, setReadFailed] = useState(false);
  const [further, setFurther] = useState<ReconciliationItemRef[]>([]);
  const [furtherFailed, setFurtherFailed] = useState(false);
  const [done, setDone] = useState<{
    message: string;
    items: ReconciliationItemRef[];
  } | null>(null);
  const booking = useAsyncAction();
  const wallet = useAsyncAction();
  const items = useAsyncAction();
  const toast = useToast();
  const started = useRef(false);
  const confirmation = useRef<HTMLParagraphElement>(null);
  const amount = amountOf(typed);

  async function readWallet() {
    setBalance(null);
    setReadFailed(false);
    const result = await wallet.run(() => walletNowAction(target.sellerId));
    if (result.ok && result.value.ok) {
      setBalance(result.value.balance);
      setCorrections(result.value.corrections);
    } else {
      setReadFailed(true);
    }
  }

  async function readFurther() {
    const result = await items.run(() =>
      furtherItemsAction(target.sellerId, order),
    );
    if (result.ok && result.value.ok) {
      setFurther(
        result.value.items.filter(
          (item) => !(target.kind === "item" && sameItem(item, target.item)),
        ),
      );
    } else {
      setFurtherFailed(true);
    }
  }

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    if (target.balance === null) void readWallet();
    if (furtherWanted) void readFurther();
  });

  useEffect(() => {
    if (step === "confirm") confirmation.current?.focus();
  }, [step]);

  function close() {
    if (!booking.isRunning) onClose();
  }

  function review() {
    const wrong = {
      direction: signed && !direction ? "Vui lòng chọn cộng hay trừ." : "",
      amount: amount === null ? "Số tiền là số đồng nguyên, lớn hơn 0." : "",
      further:
        ticked.length > MAX_FURTHER_ITEMS ? "Chọn tối đa 20 sai lệch." : "",
    };
    setErrors(wrong);
    if (!wrong.direction && !wrong.amount && !wrong.further) {
      setError("");
      setStep("confirm");
    }
  }

  function input(): AdjustmentInput {
    const value = amount as number;
    return {
      key: id,
      sellerId: target.sellerId,
      amount: signed && direction === "take" ? -value : value,
      reason: reasonOf(target),
      expectedBalance: balance as number,
      ...(target.kind === "line" ? { batchId: target.batchId } : {}),
      ...(target.kind === "item" ? { item: target.item } : {}),
      alsoSettles: ticked,
    };
  }

  async function submit() {
    if (booking.isRunning || balance === null) return;
    setError("");
    const result = await booking.run(() =>
      createAdjustmentAction(input(), order),
    );
    if (!result.ok) {
      setUnanswered(true);
      setError(NO_ANSWER);
      return;
    }
    const res = result.value;
    if (res.ok) {
      if (res.settledItems.length === 0) {
        toast.success(res.message);
        onClose();
        return;
      }
      setDone({ message: res.message, items: res.settledItems });
      setStep("settled");
      return;
    }
    setError(res.error);
    setUnanswered(res.unanswered === true);
    if (res.unanswered) return;
    setStep("fields");
    if (res.balanceChanged) {
      setRefusedBalance(true);
      void readWallet();
    }
  }

  function sentence(): string {
    const money = walletMoney(amount ?? 0);
    const seller = target.sellerId;
    if (target.kind === "repaid") {
      return `Người bán ${seller} đã chuyển khoản ${money} cho Agora?`;
    }
    if (target.kind === "written_off") {
      return `Agora xóa ${money} trong khoản nợ của người bán ${seller}?`;
    }
    const move =
      direction === "take" ? `Trừ ${money} khỏi ví` : `Cộng ${money} vào ví`;
    const corrected =
      target.kind === "line"
        ? `bút toán ${target.batchId}`
        : `sai lệch ${itemText(target.item)}`;
    return `${move} của người bán ${seller}, sửa ${corrected}?`;
  }

  const footer =
    step === "settled" ? (
      <Button key="done" onClick={onClose}>
        Đóng
      </Button>
    ) : step === "confirm" ? (
      <>
        <Button
          key="back"
          variant="outline"
          onClick={unanswered ? close : () => setStep("fields")}
          disabled={booking.isRunning}
        >
          {unanswered ? "Đóng" : "Quay lại"}
        </Button>
        <Button
          key="confirm"
          onClick={(event) => {
            if (event.detail <= 1) void submit();
          }}
          isLoading={booking.isRunning}
          disabled={booking.isRunning}
        >
          {unanswered ? "Gửi lại" : CONFIRMS[target.kind]}
        </Button>
      </>
    ) : (
      <>
        <Button key="cancel" variant="outline" onClick={close}>
          Huỷ
        </Button>
        <Button key="review" onClick={review} disabled={balance === null}>
          Tiếp tục
        </Button>
      </>
    );

  return (
    <Modal
      isOpen
      onClose={close}
      size="sm"
      title={TITLES[target.kind]}
      footer={footer}
    >
      <div className="space-y-3 text-sm">
        {done ? (
          <>
            <p>{done.message}</p>
            <ItemList
              title="Đối soát hằng đêm sẽ không báo lại:"
              items={done.items}
            />
          </>
        ) : step === "confirm" ? (
          <>
            <p ref={confirmation} tabIndex={-1} className="break-all">
              {sentence()}
            </p>
            {target.kind === "line" ? (
              <p>
                Nếu đối soát đang báo sai lệch của bút toán này, sai lệch đó
                được coi là đã sửa.
              </p>
            ) : null}
            {ticked.length ? (
              <ItemList
                title="Các sai lệch cũng được coi là đã sửa:"
                items={ticked}
              />
            ) : null}
            {target.kind === "repaid" ? <p>{SURPLUS}</p> : null}
            <p>
              Người bán đọc được số tiền và lý do. Bút toán không sửa hay xóa
              được.
            </p>
          </>
        ) : (
          <>
            <Facts target={target} />
            <p>Lý do: {reasonText(reasonOf(target))}</p>
            {signed ? (
              <>
                <RadioGroup
                  legend="Cộng hay trừ"
                  options={DIRECTIONS}
                  value={direction}
                  onChange={(value) => setDirection(value as Direction)}
                  aria-describedby={
                    errors.direction ? directionError : undefined
                  }
                />
                {errors.direction ? (
                  <p id={directionError} className="text-danger">
                    {errors.direction}
                  </p>
                ) : null}
              </>
            ) : null}
            <Input
              id={amountId}
              label="Số tiền (đồng)"
              inputMode="numeric"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              error={errors.amount || undefined}
            />
            {furtherWanted && further.length ? (
              <fieldset
                className="space-y-1"
                aria-describedby={errors.further ? furtherError : undefined}
              >
                <legend className="font-medium">
                  Sai lệch khác do cùng một lỗi (không bắt buộc)
                </legend>
                <p>
                  Chỉ chọn khi điều chỉnh này sửa luôn sai lệch đó. Sai lệch
                  không chọn vẫn được báo mỗi đêm.
                </p>
                {further.map((item) => (
                  <Checkbox
                    key={itemText(item)}
                    label={itemText(item)}
                    checked={ticked.includes(item)}
                    onCheckedChange={(on) =>
                      setTicked((now) =>
                        on ? [...now, item] : now.filter((x) => x !== item),
                      )
                    }
                  />
                ))}
                {errors.further ? (
                  <p id={furtherError} className="text-danger">
                    {errors.further}
                  </p>
                ) : null}
              </fieldset>
            ) : null}
            {furtherFailed ? (
              <p>Chưa tải được các sai lệch khác của đơn này.</p>
            ) : null}
            {balance !== null ? (
              <p>Số dư ví: {walletMoney(balance)}</p>
            ) : readFailed ? (
              <div className="flex flex-col items-start gap-2">
                <p role="alert">
                  Chưa tải được số dư ví và các điều chỉnh gần đây.
                </p>
                <Button type="button" variant="secondary" onClick={readWallet}>
                  Thử lại
                </Button>
              </div>
            ) : (
              <p>Đang tải số dư ví…</p>
            )}
            {balance !== null && corrections ? (
              <Latest corrections={corrections} />
            ) : null}
            {refusedBalance && target.kind === "repaid" ? <p>{TWICE}</p> : null}
          </>
        )}
        {error && !done ? <Alert type="error" description={error} /> : null}
      </div>
    </Modal>
  );
}
