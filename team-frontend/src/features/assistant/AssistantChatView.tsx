"use client";

import React, { useEffect, useRef, useState } from "react";

import { Link } from "@/components/ui/Link";
import { trackEcommerce } from "@/lib/analytics";
import { type AiProvenance, trackAiInteraction } from "@/lib/analytics/ai";
import { readConsent } from "@/lib/consent/consent";
import { askAssistantAction, recordAssistantFeedbackAction } from "./actions";

interface ProductCard {
  listing_id: string;
  title: string;
  price: number;
  currency: string;
  image_url: string;
  discount_rate: number;
  rating_text: string;
}

interface ChatMessage {
  id: string;
  sender: "user" | "ai";
  text: string;
  product_cards?: ProductCard[];
  suggested_followups?: string[];
  provenance?: AiProvenance;
  time: string;
}

const PLACEMENT = "assistant.suggestions";

const APOLOGY =
  "Xin lỗi, trợ lý AI đang tạm thời không phản hồi. Vui lòng thử lại.";

export function AssistantChatView({
  signedIn = false,
}: {
  signedIn?: boolean;
}) {
  const [messages, setMessages] = useState<ChatMessage[]>([
    {
      id: "msg_1",
      sender: "ai",
      text: "👋 Xin chào! Tôi là Trợ lý Mua sắm AI thông minh của sàn. Bạn đang tìm kiếm sản phẩm gì hôm nay? (Ví dụ: 'Tìm laptop dưới 25 triệu cho sinh viên IT', 'Gợi ý quà tặng bạn gái', 'Tai nghe chống ồn tốt nhất')",
      suggested_followups: [
        "iPhone 15 Pro Max có khuyến mãi gì?",
        "Tìm tai nghe chống ồn dưới 7 triệu",
        "Áo sơ mi nam công sở cao cấp",
      ],
      time: "Vừa xong",
    },
  ]);

  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);

  const [votes, setVotes] = useState<Record<string, boolean>>({});
  const [consented, setConsented] = useState(false);
  const inFlight = useRef<Set<string>>(new Set());

  useEffect(() => {
    setConsented(readConsent().analytics);
  }, []);

  const handleVote = async (requestId: string, helpful: boolean) => {
    const analytics = readConsent().analytics;
    setConsented(analytics);
    if (!analytics) return;
    if (inFlight.current.has(requestId)) return;
    if (votes[requestId] === helpful) return;
    const previous = votes[requestId];
    inFlight.current.add(requestId);
    setVotes((v) => ({ ...v, [requestId]: helpful }));
    let ok = false;
    try {
      const res = await recordAssistantFeedbackAction(requestId, helpful);
      ok = res.ok;
    } catch {
      ok = false;
    }
    if (!ok) {
      setVotes((v) => {
        const next = { ...v };
        if (previous === undefined) delete next[requestId];
        else next[requestId] = previous;
        return next;
      });
    }
    inFlight.current.delete(requestId);
  };

  const reportedShown = useRef<Set<string>>(new Set());
  useEffect(() => {
    for (const m of messages) {
      if (
        m.sender === "ai" &&
        m.product_cards &&
        m.product_cards.length > 0 &&
        !reportedShown.current.has(m.id)
      ) {
        reportedShown.current.add(m.id);
        trackAiInteraction("assistant", "shown", undefined, m.provenance);
        trackEcommerce("view_item_list", {
          items: m.product_cards.map((c, i) => ({
            itemId: c.listing_id,
            index: i + 1,
            itemListId: PLACEMENT,
            placementId: PLACEMENT,
            ...(m.provenance?.requestId
              ? { impressionId: m.provenance.requestId }
              : {}),
            ...(m.provenance?.modelVersion
              ? { modelVersion: m.provenance.modelVersion }
              : {}),
          })),
        });
      }
    }
  }, [messages]);

  const handleSend = async (textToSend?: string) => {
    const query = textToSend || input;
    if (!query.trim()) return;

    const history = messages.map((m) => m.text);

    const userMsg: ChatMessage = {
      id: `user_${Date.now()}`,
      sender: "user",
      text: query,
      time: new Date().toLocaleTimeString([], {
        hour: "2-digit",
        minute: "2-digit",
      }),
    };

    setMessages((prev) => [...prev, userMsg]);
    if (!textToSend) setInput("");
    setLoading(true);

    const now = new Date().toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
    });
    const aiId = `ai_${Date.now()}`;

    const result = await askAssistantAction(query, history);
    let aiMsg: ChatMessage;
    if (result.ok && result.reply) {
      const { reply } = result;
      aiMsg = {
        id: aiId,
        sender: "ai",
        text: reply.replyText || APOLOGY,
        product_cards: reply.productCards.map((c) => ({
          listing_id: c.listingId,
          title: c.title,
          price: c.price,
          currency: c.currency,
          image_url: c.imageUrl,
          discount_rate: c.discountRate,
          rating_text: c.ratingText,
        })),
        suggested_followups: reply.suggestedFollowups,
        provenance: {
          requestId: reply.requestId ?? "",
          modelVersion: reply.modelVersion ?? "",
        },
        time: now,
      };
    } else {
      aiMsg = { id: aiId, sender: "ai", text: APOLOGY, time: now };
    }
    setMessages((prev) => [...prev, aiMsg]);
    setLoading(false);
  };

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
                    {msg.product_cards.map((p) => (
                      <div
                        key={p.listing_id}
                        className="bg-surface-card border border-border-subtle rounded-xl p-3 shadow-sm hover:shadow-md transition-all flex flex-col sm:flex-row items-center gap-3.5"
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
                              {p.price.toLocaleString()} ₫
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
                                trackAiInteraction(
                                  "assistant",
                                  "accepted",
                                  p.listing_id,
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
                            <Link
                              href={"/checkout"}
                              onClick={() =>
                                trackAiInteraction(
                                  "assistant",
                                  "accepted",
                                  p.listing_id,
                                  msg.provenance,
                                )
                              }
                              variant="danger"
                              size="xs"
                              fullWidth
                            >
                              Mua Ngay
                            </Link>
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}

                <div className="text-xs text-text-disabled mt-2 text-right">
                  {msg.time}
                </div>
              </div>
            </div>

            {signedIn &&
              consented &&
              msg.sender === "ai" &&
              msg.provenance?.requestId && (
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
                        onClick={() => handleVote(requestId, b.helpful)}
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
                    onClick={() => handleSend(f)}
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
          <div className="flex items-center gap-2 text-text-disabled text-xs italic pl-10">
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
          handleSend();
        }}
        className="mt-4 flex gap-2"
      >
        <input
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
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
