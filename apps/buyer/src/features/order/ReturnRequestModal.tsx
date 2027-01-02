"use client";

import { unstable_rethrow } from "next/navigation";

import {
  ReturnKind,
  ReturnReason,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  RETURN_ASKS,
  amountAsk,
  kindNote,
  quoteLines,
} from "@fe-platform/contract/views/returnForm";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Input } from "@fe-platform/ui/adapters/Input";
import { LineQuantityList } from "@fe-platform/ui/adapters/LineQuantityList";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import type React from "react";
import {
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import type { ViewOrderItem } from "@/lib/gateway/orders";
import type { ClaimContent, ViewQuote } from "@/lib/gateway/undos";

import { OrderItemThumb } from "./OrderItemThumb";
import { QuoteFailure } from "./QuoteFailure";
import { createReturnRequestAction } from "./actions";
import { useQuote } from "./useQuote";

type Kind = ClaimContent["kind"];
type Reason = keyof typeof ReturnReason;
type Field = "reason" | "lines" | "amount" | "note";

interface SentRequest {
  content: string;
  key: string;
  before?: string[];
  lost: boolean;
}

const TYPING_PAUSE = 400;
const NOTE_LIMIT = 500;
const KINDS: readonly { value: Kind; testId: string }[] = [
  { value: "GOODS", testId: "return-kind-goods" },
  { value: "REFUND_ONLY", testId: "return-kind-refund-only" },
];
const SENT = "Đã gửi yêu cầu.";
const SENT_BEFORE = "Yêu cầu này đã được gửi trước đó và đã có kết quả.";
const NO_ANSWER =
  "Chưa nhận được kết quả. Hãy bấm gửi lại trên biểu mẫu này, yêu cầu sẽ không bị tạo hai lần.";

const FIELDS: Record<Field, string[]> = {
  reason: ['[data-testid="return-reason"]'],
  lines: [
    '[data-testid="return-lines"] [aria-invalid="true"]',
    '[data-testid="return-lines"] [role="spinbutton"]',
  ],
  amount: ['[data-testid="return-amount"]'],
  note: ['[data-testid="return-reason-detail"]'],
};

const textareaClass =
  "block w-full rounded-lg border border-border-subtle bg-surface-card px-3.5 py-2 text-sm text-text-primary shadow-2xs transition duration-150 placeholder:text-text-disabled focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:cursor-not-allowed disabled:opacity-50";

const OpenForm = createContext<() => void>(() => {});

export function ReturnRequestButton({
  size = "md",
  disabled = false,
  moneyOnly = false,
}: {
  size?: "sm" | "md";
  disabled?: boolean;
  moneyOnly?: boolean;
}) {
  const open = useContext(OpenForm);
  return (
    <Button
      variant="outline"
      size={size}
      fullWidth="mobile"
      disabled={disabled}
      onClick={open}
    >
      {moneyOnly ? "Yêu cầu hoàn thêm tiền" : "Yêu cầu trả hàng"}
    </Button>
  );
}

export function ReturnRequestForm({
  orderId,
  lines,
  returnIds,
  children,
}: {
  orderId: string;
  lines?: ViewOrderItem[];
  returnIds?: string[];
  children: React.ReactNode;
}) {
  const toast = useToast();
  const noteId = useId();
  const body = useRef<HTMLDivElement>(null);
  const [isOpen, setOpen] = useState(false);
  const [chosenKind, setKind] = useState<Kind>("GOODS");
  const [chosenReason, setReason] = useState<Reason | "">("");
  const [units, setUnits] = useState<Record<string, number>>({});
  const [typed, setTyped] = useState("");
  const [detail, setDetail] = useState("");
  const [tried, setTried] = useState(false);
  const [failure, setFailure] = useState("");
  const [known, setKnown] = useState<ViewQuote | null>(null);
  const [first, setFirst] = useState<ViewQuote | null>(null);
  const [refused, setRefused] = useState<object | null>(null);
  const [request, setRequest] = useState<SentRequest | null>(null);
  const { isRunning: pending, run } = useAsyncAction();

  const linesSeen = useRef<ViewOrderItem[]>([]);
  if (lines) linesSeen.current = lines;
  const orderLines = linesSeen.current;
  const idsSeen = useRef(returnIds);
  if (returnIds) idsSeen.current = returnIds;

  useEffect(() => {
    if (!request?.lost || !request.before || !returnIds) return;
    const { before } = request;
    if (returnIds.every((id) => before.includes(id))) return;
    setRequest(null);
    setOpen(false);
    toast.success(SENT);
  }, [request, returnIds, toast]);

  const leftQuote = useQuote(isOpen ? { orderId, ask: "whatIsLeft" } : null, 0);
  const leftResult = leftQuote.result;
  if (isOpen && leftResult?.status === "ok" && known !== leftResult.quote) {
    setKnown(leftResult.quote);
    if (!first) setFirst(leftResult.quote);
  }
  const leftFailed = leftResult !== null && leftResult.status !== "ok";
  const left = leftFailed ? null : known;

  const blocked = left?.goodsBlocked ?? false;
  const kind: Kind = blocked ? "REFUND_ONLY" : chosenKind;
  const reason =
    chosenReason && RETURN_ASKS[kind].includes(chosenReason)
      ? chosenReason
      : "";

  const leftIn = (answer: ViewQuote | null, id: string) =>
    answer?.lines.find((line) => line.orderItemId === id)?.left ?? 0;
  const maxOf = (id: string) => leftIn(left, id);
  const firstInAll = orderLines.reduce(
    (sum, line) => sum + leftIn(first, line.id),
    0,
  );
  const unitsOf = (id: string) =>
    units[id] ?? (firstInAll === 1 && leftIn(first, id) === 1 ? 1 : 0);
  const chosen = orderLines
    .map((line) => ({ orderItemId: line.id, quantity: unitsOf(line.id) }))
    .filter((line) => line.quantity > 0);
  const above = chosen.some((line) => line.quantity > maxOf(line.orderItemId));
  const amount = amountAsk(typed, left ? left.claimLimit : null);

  let draft: ClaimContent | null = null;
  if (left && reason) {
    draft =
      kind === "GOODS"
        ? { kind, reason, lines: chosen }
        : { kind, reason, amount: Number(typed.trim()) };
  }
  const repeat =
    draft !== null &&
    request?.lost === true &&
    request.content === JSON.stringify(draft);
  const sendable = kind === "GOODS" ? chosen.length > 0 && !above : amount.ok;
  const claim = repeat || sendable ? draft : null;

  const contentQuote = useQuote(
    isOpen && claim ? { orderId, ask: "newReturn", claim } : null,
    TYPING_PAUSE,
  );
  const result = contentQuote.result;
  const quote = result?.status === "ok" ? result.quote : null;
  if (result?.status === "refused" && refused !== result) {
    setRefused(result);
    setFailure(result.error);
    leftQuote.askAgain();
  }

  const missing: Field | undefined = !reason
    ? "reason"
    : kind === "GOODS" && !claim
      ? "lines"
      : kind === "REFUND_ONLY" && !claim
        ? "amount"
        : reason === "OTHER" && !detail.trim()
          ? "note"
          : undefined;

  const notes = kindNote(kind, blocked);
  const alerts = [
    ...new Set([
      repeat ? NO_ANSWER : "",
      failure,
      result?.status === "refused" ? result.error : "",
      leftResult?.status === "refused" ? leftResult.error : "",
    ]),
  ].filter((text) => text && !notes.includes(text));

  function reset() {
    setKind("GOODS");
    setReason("");
    setUnits({});
    setTyped("");
    setDetail("");
    setTried(false);
    setFailure("");
    setKnown(null);
    setFirst(null);
  }

  function open() {
    if (!request?.lost) reset();
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  function changeKind(next: Kind) {
    setKind(next);
    setReason((cur) => (cur && RETURN_ASKS[next].includes(cur) ? cur : ""));
    setUnits({});
    setTyped("");
    setTried(false);
    setFailure("");
  }

  function focus(field: Field) {
    for (const selector of FIELDS[field]) {
      const target = body.current?.querySelector<HTMLElement>(selector);
      if (target) {
        target.focus();
        return;
      }
    }
  }

  function submit() {
    if (pending) return;
    if (missing) {
      setTried(true);
      focus(missing);
      return;
    }
    if (!claim || (!quote && !repeat)) return;
    const sent = claim;
    const content = JSON.stringify(sent);
    const same = request?.content === content ? request : null;
    const current: SentRequest = {
      content,
      key: same?.key ?? crypto.randomUUID(),
      before: same ? same.before : idsSeen.current,
      lost: false,
    };
    setRequest(current);
    setFailure("");
    void run(async () => {
      const res = await createReturnRequestAction(
        orderId,
        sent,
        detail.trim(),
        current.key,
      ).catch((thrown) => {
        unstable_rethrow(thrown);
        return {
          ok: false as const,
          error: NO_ANSWER,
          unknown: true as const,
        };
      });
      if (res.ok) {
        setRequest(null);
        setOpen(false);
        toast.success(res.repeated ? SENT_BEFORE : SENT);
      } else if (res.unknown) {
        setRequest({ ...current, lost: true });
        setFailure(NO_ANSWER);
      } else {
        setFailure(res.error);
        leftQuote.askAgain();
        contentQuote.askAgain();
      }
    });
  }

  const hint =
    kind === "GOODS"
      ? "Chọn lý do và sản phẩm để xem số tiền hoàn."
      : "Chọn lý do và nhập số tiền để xem số tiền hoàn.";
  const running = claim ? !result : !left && !leftFailed;
  const amountError = tried || typed ? amount.error : "";

  return (
    <OpenForm.Provider value={open}>
      {children}
      <Modal
        isOpen={isOpen}
        onClose={close}
        size="md"
        title="Yêu cầu trả hàng / hoàn tiền"
        footer={
          <>
            <Button variant="outline" disabled={pending} onClick={close}>
              Đóng
            </Button>
            <Button
              data-testid="return-submit"
              isLoading={pending}
              disabled={!left || (!missing && !quote && !repeat)}
              onClick={submit}
            >
              Gửi yêu cầu
            </Button>
          </>
        }
      >
        <div ref={body} className="space-y-4">
          <div className="space-y-2">
            <RadioGroup
              legend="Bạn muốn"
              aria-describedby={notes.length > 0 ? noteId : undefined}
              value={kind}
              disabled={pending}
              options={KINDS.map(({ value, testId }) => ({
                value,
                testId,
                label: labelOf("returnKindChoice", value),
                disabled: value === "GOODS" && blocked,
              }))}
              onChange={(value) => changeKind(value as Kind)}
            />
            {notes.length > 0 && (
              <div
                id={noteId}
                data-testid="return-kind-note"
                className="text-sm text-text-primary"
              >
                {notes.map((text) => (
                  <p key={text}>{text}</p>
                ))}
              </div>
            )}
          </div>

          <Select
            label="Lý do"
            required
            error={tried && !reason ? "Vui lòng chọn lý do." : undefined}
            data-testid="return-reason"
            placeholder="Chọn lý do"
            value={reason}
            disabled={pending}
            options={RETURN_ASKS[kind].map((value) => ({
              value,
              label: labelOf("returnReasonChoice", value),
            }))}
            onChange={(e) => {
              setReason(e.target.value as Reason | "");
              setFailure("");
            }}
          />

          {kind === "GOODS" && left && (
            <div data-testid="return-lines">
              <LineQuantityList
                label="Sản phẩm muốn trả"
                disabled={pending}
                limitText={(max) =>
                  max > 0
                    ? `Còn trả được ${max}`
                    : "Không còn sản phẩm nào có thể trả."
                }
                lines={orderLines.map((line) => ({
                  id: line.id,
                  name: line.title,
                  note:
                    [line.variantName, line.bundleId ? "Combo" : ""]
                      .filter(Boolean)
                      .join(" · ") || undefined,
                  image: (
                    <OrderItemThumb
                      imageUrl={line.imageUrl}
                      title={line.title}
                    />
                  ),
                  max: maxOf(line.id),
                  value: unitsOf(line.id),
                }))}
                onChange={(id, value) => {
                  setUnits((cur) => ({ ...cur, [id]: value }));
                  setFailure("");
                }}
              />
              {tried && chosen.length === 0 && (
                <p role="alert" className="text-sm text-text-primary">
                  Vui lòng chọn sản phẩm muốn trả.
                </p>
              )}
            </div>
          )}

          {kind === "REFUND_ONLY" &&
            (amount.field ? (
              <Input
                required
                label="Số tiền hoàn (đ)"
                error={amountError || undefined}
                helperText={amountError ? undefined : amount.help || undefined}
                data-testid="return-amount"
                type="number"
                inputMode="numeric"
                min={0}
                value={typed}
                disabled={pending}
                onChange={(e) => {
                  setTyped(e.target.value);
                  setFailure("");
                }}
              />
            ) : (
              <p className="text-sm text-text-primary">{amount.help}</p>
            ))}

          <FormItem
            label="Mô tả thêm"
            required={reason === "OTHER"}
            status={
              tried && reason === "OTHER" && !detail.trim()
                ? "error"
                : undefined
            }
            help={
              tried && reason === "OTHER" && !detail.trim()
                ? "Vui lòng mô tả lý do."
                : undefined
            }
          >
            <textarea
              data-testid="return-reason-detail"
              rows={3}
              maxLength={NOTE_LIMIT}
              value={detail}
              disabled={pending}
              onChange={(e) => setDetail(e.target.value)}
              className={textareaClass}
            />
          </FormItem>

          <div
            data-testid="return-quote"
            aria-live="polite"
            className="text-sm text-text-secondary"
          >
            {quote ? (
              quoteLines({
                kind: ReturnKind[kind],
                reason: ReturnReason[reason || "UNSPECIFIED"],
                channel: quote.channel,
                asked: quote.asked,
                goods: quote.goods,
                shipping: quote.shipping,
                shippingLeft: quote.shippingLeft,
                money: quote.money,
                xu: quote.xu,
              }).map((text) => <p key={text}>{text}</p>)
            ) : running ? (
              <p>Đang tính số tiền hoàn…</p>
            ) : (
              !claim && left && <p>{hint}</p>
            )}
          </div>
          {leftResult?.status === "unavailable" && (
            <QuoteFailure onRetry={leftQuote.askAgain} />
          )}
          {result?.status === "unavailable" && (
            <QuoteFailure onRetry={contentQuote.askAgain} />
          )}
          {alerts.map((text) => (
            <p key={text} role="alert" className="text-sm text-text-primary">
              {text}
            </p>
          ))}
        </div>
      </Modal>
    </OpenForm.Provider>
  );
}
