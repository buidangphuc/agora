"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useEffect, useRef, useState } from "react";

import { trackEcommerce } from "@/lib/analytics";
import { type AiProvenance, trackAiInteraction } from "@/lib/analytics/ai";
import { AssistantChatView, type ChatMessage } from "./AssistantChatView";
import { askAssistantAction } from "./actions";

const PLACEMENT = "assistant.suggestions";

const APOLOGY =
  "Xin lỗi, trợ lý AI đang tạm thời không phản hồi. Vui lòng thử lại.";

export function AssistantChat() {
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
  const ask = useAsyncAction();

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

    await ask.run(async () => {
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
    });
  };
  return (
    <AssistantChatView
      messages={messages}
      input={input}
      loading={ask.isRunning}
      onInputChange={setInput}
      onSend={handleSend}
      onProductOpen={(listingId: string, provenance?: AiProvenance) =>
        trackAiInteraction("assistant", "accepted", listingId, provenance)
      }
    />
  );
}
