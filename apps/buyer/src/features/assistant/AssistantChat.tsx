"use client";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { useAsyncAction } from "@fe-platform/ui";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { formatTime } from "@/domain/dateTime";
import { type AiProvenance, trackAiInteraction } from "@/lib/analytics/ai";
import { trackEcommerce } from "@fe-platform/analytics";
import { readConsent } from "@fe-platform/analytics/consent";
import { loginPath } from "@fe-platform/session/return-url";
import { AssistantChatView, type ChatMessage } from "./AssistantChatView";
import {
  askAssistantAction,
  buyNowFromAssistantAction,
  recordAssistantFeedbackAction,
} from "./actions";

const PLACEMENT = "assistant.suggestions";

function cardItem(
  listingId: string,
  position: number,
  provenance?: AiProvenance,
) {
  return {
    itemId: listingId,
    index: position,
    itemListId: PLACEMENT,
    placementId: PLACEMENT,
    ...(provenance?.requestId ? { impressionId: provenance.requestId } : {}),
    ...(provenance?.modelVersion
      ? { modelVersion: provenance.modelVersion }
      : {}),
  };
}

const APOLOGY =
  "Xin lỗi, trợ lý AI đang tạm thời không phản hồi. Vui lòng thử lại.";

export function AssistantChat({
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
        "Điện thoại Cua Đồng C15 có khuyến mãi gì?",
        "Tìm tai nghe chống ồn dưới 7 triệu",
        "Áo sơ mi nam công sở cao cấp",
      ],
      time: "Vừa xong",
    },
  ]);

  const [input, setInput] = useState("");
  const ask = useAsyncAction();
  const router = useRouter();
  const buy = useAsyncAction();
  const [buying, setBuying] = useState<{
    messageId: string;
    listingId: string;
  }>();
  const leaving = useRef(false);
  const [buyFailure, setBuyFailure] = useState<{
    messageId: string;
    listingId: string;
    text: string;
  }>();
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
    } catch (thrown) {
      unstable_rethrow(thrown);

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

  const reportCardClick = (
    listingId: string,
    position: number,
    provenance?: AiProvenance,
  ) => {
    trackEcommerce("select_item", {
      items: [cardItem(listingId, position, provenance)],
    });
    trackAiInteraction("assistant", "accepted", listingId, provenance);
  };

  const handleBuy = async (
    messageId: string,
    listingId: string,
    position: number,
    provenance?: AiProvenance,
  ) => {
    if (leaving.current) return;
    await buy.run(async () => {
      setBuying({ messageId, listingId });
      setBuyFailure(undefined);
      reportCardClick(listingId, position, provenance);
      const leave = (href: string) => {
        leaving.current = true;
        router.push(href);
      };
      const fail = (text: string) => {
        setBuying(undefined);
        setBuyFailure({ messageId, listingId, text });
      };
      try {
        const res = await buyNowFromAssistantAction(listingId);
        if (res.ok) {
          trackEcommerce("add_to_cart", {
            currency: "VND",
            value: res.price,
            items: [
              {
                itemId: listingId,
                itemName: res.title,
                price: res.price,
                quantity: 1,
                itemCategory: res.categoryId,
              },
            ],
          });
          leave(`/checkout?items=${encodeURIComponent(res.itemId)}`);
        } else if ("guest" in res) {
          leave(loginPath(`/listing/${listingId}`));
        } else if ("openListing" in res) {
          leave(`/listing/${listingId}`);
        } else {
          fail(res.error);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        fail(GENERIC_ERROR_MESSAGE);
      }
    });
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
          items: m.product_cards.map((c, i) =>
            cardItem(c.listing_id, i + 1, m.provenance),
          ),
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
        time: formatTime(new Date()),
      };

      setMessages((prev) => [...prev, userMsg]);
      if (!textToSend) setInput("");

      const now = formatTime(new Date());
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
      onProductOpen={reportCardClick}
      onBuy={handleBuy}
      buying={buying}
      buyFailure={buyFailure}
      canVote={signedIn && consented}
      votes={votes}
      onVote={handleVote}
    />
  );
}
