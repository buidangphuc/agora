"use client";

import type { AiProvenance } from "@/lib/analytics/ai";
import { formatMoney } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";

export interface ProductCard {
  listing_id: string;
  title: string;
  price: number;
  currency: string;
  image_url: string;
  discount_rate: number;
  rating_text: string;
}

export interface ChatMessage {
  id: string;
  sender: "user" | "ai";
  text: string;
  product_cards?: ProductCard[];
  suggested_followups?: string[];
  provenance?: AiProvenance;
  time: string;
}

export function AssistantChatView({
  messages,
  input,
  loading,
  onInputChange,
  onSend,
  onProductOpen,
  onBuy,
  buying,
  buyFailure,
  canVote = false,
  votes = {},
  onVote,
}: {
  messages: ChatMessage[];
  input: string;
  loading: boolean;
  onInputChange: (value: string) => void;
  onSend: (text?: string) => void;
  onProductOpen: (
    listingId: string,
    position: number,
    provenance?: AiProvenance,
  ) => void;
  onBuy: (
    messageId: string,
    listingId: string,
    position: number,
    provenance?: AiProvenance,
  ) => void;
  buying?: { messageId: string; listingId: string };
  buyFailure?: { messageId: string; listingId: string; text: string };
  canVote?: boolean;
  votes?: Record<string, boolean>;
  onVote?: (requestId: string, helpful: boolean) => void;
}) {
  return (
    <div className="max-w-4xl mx-auto p-4 sm:p-6 min-h-viewport-main flex flex-col">
      {/* Header */}
      <div className="bg-gradient-to-r from-purple-600 via-primary-600 to-blue-600 rounded-2xl p-6 text-text-inverse shadow-lg mb-4 flex items-center justify-between">
        <div>
          <div className="flex items-center gap-2">
            <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-text-inverse/20 backdrop-blur-sm">
              ✨ RAG AI COPILOT
            </span>
            <h1 className="text-xl sm:text-2xl font-black tracking-tight">
              Trợ Lý Mua Sắm AI Thông Minh
            </h1>
          </div>
          <p className="text-sm text-text-inverse/80 mt-1">
            Hiểu ngôn ngữ tự nhiên, gợi ý sản phẩm tức thì kèm thẻ tương tác
            1-click
          </p>
        </div>
        <div className="hidden sm:block text-4xl">🤖</div>
      </div>

      {/* Messages Container */}
      <div className="flex-1 bg-surface-card rounded-2xl border border-border-subtle shadow-sm p-4 sm:p-6 overflow-y-auto space-y-5">
        {messages.map((msg) => (
          <div
            key={msg.id}
            className={`flex flex-col ${msg.sender === "user" ? "items-end" : "items-start"}`}
          >
            <div className="flex items-start gap-2.5 max-w-bubble-wide">
              {msg.sender === "ai" && (
                <div className="w-8 h-8 rounded-full bg-primary-600 text-text-inverse flex items-center justify-center font-bold text-xs shrink-0 shadow">
                  AI
                </div>
              )}

              <div
                className={`p-4 rounded-2xl text-sm leading-relaxed ${
                  msg.sender === "user"
                    ? "bg-primary-600 text-text-inverse rounded-tr-none shadow-md"
                    : "bg-surface-page text-text-primary border border-border-subtle rounded-tl-none"
                }`}
              >
                <p className="whitespace-pre-wrap">{msg.text}</p>

                {/* Embedded Product Cards */}
                {msg.product_cards && msg.product_cards.length > 0 && (
                  <div className="mt-3.5 space-y-3">
                    {msg.product_cards.map((p, i) => (
                      <div
                        key={p.listing_id}
                        className="bg-surface-card border border-border-subtle rounded-xl p-3 shadow-sm hover:shadow-md transition-all flex flex-col sm:flex-row sm:flex-wrap items-center gap-3.5"
                      >
                        <img
                          src={p.image_url}
                          alt={p.title}
                          className="w-20 h-20 object-cover rounded-lg shrink-0"
                        />
                        <div className="flex-1 min-w-0">
                          <h4 className="font-bold text-text-primary text-sm line-clamp-1">
                            {p.title}
                          </h4>
                          {p.rating_text && (
                            <div className="text-xs text-text-warning font-medium mt-0.5">
                              {p.rating_text}
                            </div>
                          )}
                          <div className="flex items-center gap-2 mt-1">
                            <span className="text-base font-black text-text-danger">
                              {formatMoney(p.price)}
                            </span>
                            {p.discount_rate > 0 && (
                              <span className="text-xs font-bold bg-surface-danger text-text-danger px-1.5 py-0.5 rounded">
                                -{p.discount_rate}%
                              </span>
                            )}
                          </div>
                        </div>

                        <div className="flex sm:flex-col gap-2 w-full sm:w-auto">
                          <span className="flex-1 sm:flex-none">
                            <Link
                              href={`/listing/${p.listing_id}`}
                              onClick={() =>
                                onProductOpen(
                                  p.listing_id,
                                  i + 1,
                                  msg.provenance,
                                )
                              }
                              variant="primary"
                              size="xs"
                              fullWidth
                            >
                              Xem Ngay
                            </Link>
                          </span>
                          <span className="flex-1 sm:flex-none">
                            <Button
                              variant="danger"
                              size="sm"
                              fullWidth
                              isLoading={
                                buying?.messageId === msg.id &&
                                buying.listingId === p.listing_id
                              }
                              disabled={buying !== undefined}
                              onClick={() =>
                                onBuy(
                                  msg.id,
                                  p.listing_id,
                                  i + 1,
                                  msg.provenance,
                                )
                              }
                            >
                              Mua Ngay
                            </Button>
                          </span>
                        </div>
                        {buyFailure?.messageId === msg.id &&
                          buyFailure.listingId === p.listing_id && (
                            <p
                              role="alert"
                              className="w-full text-xs text-text-danger"
                            >
                              {buyFailure.text}
                            </p>
                          )}
                      </div>
                    ))}
                  </div>
                )}

                <div className="text-xs text-text-secondary mt-2 text-right">
                  {msg.time}
                </div>
              </div>
            </div>

            {canVote && msg.sender === "ai" && msg.provenance?.requestId && (
              <div className="flex gap-2 mt-2 ml-10">
                {[
                  { helpful: true, label: "Hữu ích", icon: "👍" },
                  { helpful: false, label: "Không hữu ích", icon: "👎" },
                ].map((b) => {
                  const requestId = msg.provenance?.requestId ?? "";
                  return (
                    <button
                      key={b.label}
                      type="button"
                      aria-label={b.label}
                      aria-pressed={votes[requestId] === b.helpful}
                      onClick={() => onVote?.(requestId, b.helpful)}
                      className="px-2 py-1 rounded-full text-xs border border-border-subtle aria-pressed:bg-primary-100"
                    >
                      <span aria-hidden="true">{b.icon}</span>
                    </button>
                  );
                })}
              </div>
            )}

            {/* Suggested Followups */}
            {msg.suggested_followups && msg.suggested_followups.length > 0 && (
              <div className="flex flex-wrap gap-2 mt-2 ml-10">
                {msg.suggested_followups.map((f) => (
                  <button
                    key={f}
                    type="button"
                    onClick={() => onSend(f)}
                    className="px-3 py-1 bg-primary-50 hover:bg-primary-100 text-primary-700 border border-primary-200 rounded-full text-xs font-medium transition-all shadow-2xs text-left"
                  >
                    <span aria-hidden="true">💡 </span>
                    <span>{f}</span>
                  </button>
                ))}
              </div>
            )}
          </div>
        ))}

        {loading && (
          <div className="flex items-center gap-2 text-text-secondary text-xs italic pl-10">
            <div className="w-2 h-2 bg-primary-600 rounded-full animate-bounce" />
            <div className="w-2 h-2 bg-primary-600 rounded-full animate-bounce [animation-delay:0.2s]" />
            <div className="w-2 h-2 bg-primary-600 rounded-full animate-bounce [animation-delay:0.4s]" />
            <span>AI đang truy vấn catalog và phân tích vector...</span>
          </div>
        )}
      </div>

      {/* Input Box */}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onSend();
        }}
        className="mt-4 flex gap-2"
      >
        <input
          type="text"
          value={input}
          onChange={(e) => onInputChange(e.target.value)}
          placeholder="Nhập câu hỏi mua sắm (VD: 'Tìm tai nghe pin trâu dưới 5 triệu')..."
          className="flex-1 px-4 py-3 bg-surface-card border border-border-strong rounded-xl text-sm focus:outline-hidden focus:ring-2 focus:ring-primary-500 shadow-sm"
        />
        <button
          type="submit"
          disabled={loading || !input.trim()}
          className="px-6 py-3 bg-primary-600 hover:bg-primary-700 disabled:opacity-50 text-text-inverse font-bold text-sm rounded-xl transition-all shadow-md flex items-center gap-2"
        >
          <span>Gửi</span>
          <span>➔</span>
        </button>
      </form>
    </div>
  );
}
