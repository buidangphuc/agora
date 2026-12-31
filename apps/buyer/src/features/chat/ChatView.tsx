"use client";

import NextLink from "next/link";
import type { FormEvent, ReactNode, RefObject } from "react";

import type { ViewChatMessage, ViewChatThread } from "@/lib/gateway/chat";
import type { ShopRef } from "@/lib/gateway/shops";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Image } from "@fe-platform/ui/adapters/Image";
import { Link } from "@fe-platform/ui/adapters/Link";
import { isListingCardMessage } from "./domain/messages";
import { shopHref, shopLabel } from "./domain/shop";
import { ERASED_MESSAGE, quickReplyText } from "./domain/texts";

function ThreadPicture({
  thread,
  children,
}: {
  thread: ViewChatThread;
  children: ReactNode;
}) {
  if (!thread.listingImageUrl) return children;
  return (
    <div className="w-10 shrink-0">
      <Image
        src={thread.listingImageUrl}
        alt={thread.listingTitle}
        aspect="square"
        radius="lg"
        fallback={children}
      />
    </div>
  );
}

export function ChatView({
  threads,
  activeThread,
  messages,
  shops = {},
  hasOlder,
  loadingOlder,
  olderFailed,
  currentUserId,
  isSeller,
  text,
  sending,
  searchFilter,
  searchResults,
  searching,
  copilotReplies,
  copilotLoading,
  copilotDisabled,
  quickReplies,
  messagesContainerRef,
  onSearchFilterChange,
  onSelectSearchResult,
  onSelectThread,
  onLoadOlder,
  onCloseThread,
  onLoadCopilot,
  onInsertSuggestion,
  onQuickReply,
  onComposerChange,
  onSend,
}: {
  threads: ViewChatThread[];
  activeThread?: ViewChatThread;
  messages: ViewChatMessage[];
  shops?: Record<string, ShopRef>;
  hasOlder: boolean;
  loadingOlder: boolean;
  olderFailed: boolean;
  currentUserId: string;
  isSeller: boolean;
  text: string;
  sending: boolean;
  searchFilter: string;
  searchResults: ViewChatMessage[];
  searching: boolean;
  copilotReplies: string[];
  copilotLoading: boolean;
  copilotDisabled?: boolean;
  quickReplies: string[];
  messagesContainerRef: RefObject<HTMLDivElement | null>;
  onSearchFilterChange: (value: string) => void;
  onSelectSearchResult: (message: ViewChatMessage) => void;
  onSelectThread: (thread: ViewChatThread) => void;
  onLoadOlder: () => void;
  onCloseThread: () => void;
  onLoadCopilot: () => void;
  onInsertSuggestion: (suggestion: string) => void;
  onQuickReply: (reply: string) => void;
  onComposerChange: (value: string) => void;
  onSend: (e: FormEvent) => void;
}) {
  const isSearching = searchFilter.trim().length > 0;
  const sellerName = (sellerId: string) =>
    shopLabel(sellerId, shops[sellerId]?.name);
  const senderName = (m: ViewChatMessage) => {
    const thread = threads.find((t) => t.id === m.threadId);
    if (thread) {
      return thread.sellerId === m.senderId
        ? sellerName(thread.sellerId)
        : m.senderName;
    }
    if (m.senderId === currentUserId) return m.senderName;
    return shops[m.senderId]?.name || `Người dùng #${m.senderId.slice(0, 6)}`;
  };

  return (
    <div className="flex h-chat min-h-chat max-h-chat overflow-hidden rounded-2xl border border-border-subtle bg-surface-card shadow-sm">
      {/* Threads List (Left) */}
      <div
        className={`${
          activeThread ? "hidden sm:flex" : "flex w-full"
        } border-r border-border-subtle sm:w-80 md:w-96 flex-col bg-neutral-50/40`}
      >
        <div className="border-b border-border-subtle p-4 bg-surface-card">
          <div className="flex items-center justify-between mb-2">
            <h1 className="text-base font-bold text-text-primary flex items-center gap-2">
              <span className="text-lg">💬</span> Hộp thư tin nhắn
            </h1>
            <span className="text-xs font-semibold text-action-primary bg-primary-50 px-2 py-0.5 rounded-full border border-primary-100">
              {threads.length} hội thoại
            </span>
          </div>
          <div className="relative">
            <input
              type="text"
              value={searchFilter}
              onChange={(e) => onSearchFilterChange(e.target.value)}
              placeholder="Tìm kiếm cuộc trò chuyện..."
              className="w-full rounded-xl border border-border-subtle bg-neutral-50/80 px-3.5 py-1.5 text-xs text-text-primary placeholder-text-disabled focus:bg-surface-card focus:border-action-primary focus:outline-hidden transition"
            />
          </div>
        </div>

        <div className="flex-1 overflow-y-auto divide-y divide-border-subtle">
          {isSearching ? (
            searching ? (
              <div className="p-8 text-center text-xs text-text-disabled flex flex-col items-center justify-center gap-2">
                <span className="text-2xl">🔎</span>
                <span>Đang tìm tin nhắn...</span>
              </div>
            ) : searchResults.length === 0 ? (
              <div className="p-8 text-center text-xs text-text-disabled flex flex-col items-center justify-center gap-2">
                <span className="text-2xl">📭</span>
                <span>Không tìm thấy tin nhắn nào.</span>
              </div>
            ) : (
              searchResults.map((m) => (
                <button
                  type="button"
                  key={m.id}
                  onClick={() => onSelectSearchResult(m)}
                  className="w-full text-left flex items-start gap-3 p-3.5 transition cursor-pointer hover:bg-surface-card/80"
                >
                  <div className="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-gradient-to-br from-primary-600/20 to-primary-100 text-sm font-bold text-action-primary shadow-2xs">
                    💬
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center justify-between mb-0.5">
                      <p className="truncate text-xs font-bold text-text-primary">
                        {senderName(m)}
                      </p>
                      {m.createdAt && (
                        <span className="text-xs text-text-disabled font-normal">
                          {m.createdAt}
                        </span>
                      )}
                    </div>
                    <p className="truncate text-xs text-text-secondary">
                      {m.erased ? ERASED_MESSAGE : m.content}
                    </p>
                  </div>
                </button>
              ))
            )
          ) : threads.length === 0 ? (
            <div className="p-8 text-center text-xs text-text-disabled flex flex-col items-center justify-center gap-2">
              <span className="text-2xl">📭</span>
              <span>Không tìm thấy cuộc trò chuyện nào.</span>
            </div>
          ) : (
            threads.map((t) => {
              const isSelected = t.id === activeThread?.id;
              const isBuyer = t.buyerId === currentUserId;
              const unreadCount = isBuyer
                ? t.unreadCountBuyer
                : t.unreadCountSeller;
              const partner = isBuyer
                ? sellerName(t.sellerId)
                : `Người mua #${t.buyerId.slice(0, 6)}`;

              return (
                <button
                  type="button"
                  key={t.id}
                  onClick={() => onSelectThread(t)}
                  className={`w-full text-left flex items-start gap-3 p-3.5 transition cursor-pointer ${
                    isSelected
                      ? "bg-primary-50/80 border-l-4 border-action-primary font-medium shadow-2xs"
                      : "hover:bg-surface-card/80"
                  }`}
                >
                  <div className="relative">
                    <ThreadPicture thread={t}>
                      <div className="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-gradient-to-br from-primary-600/20 to-primary-100 text-sm font-bold text-action-primary shadow-2xs">
                        {isBuyer ? "🏪" : "👤"}
                      </div>
                    </ThreadPicture>
                    <span className="absolute bottom-0 right-0 h-2.5 w-2.5 rounded-full bg-success ring-2 ring-white" />
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center justify-between mb-0.5">
                      <p className="truncate text-xs font-bold text-text-primary">
                        {partner}
                      </p>
                      {t.lastMessageAt && (
                        <span className="text-xs text-text-disabled font-normal">
                          {t.lastMessageAt}
                        </span>
                      )}
                    </div>
                    {t.listingTitle && (
                      <p className="truncate text-xs text-action-primary font-medium mb-0.5">
                        📦 {t.listingTitle}
                      </p>
                    )}
                    <p className="truncate text-xs text-text-secondary">
                      {t.lastMessageErased
                        ? ERASED_MESSAGE
                        : t.lastMessageText || "Bắt đầu cuộc trò chuyện..."}
                    </p>
                  </div>
                  {unreadCount > 0 && (
                    <span className="rounded-full bg-action-primary px-1.5 py-0.5 text-xs font-bold text-text-inverse shadow-2xs">
                      {unreadCount}
                    </span>
                  )}
                </button>
              );
            })
          )}
        </div>
      </div>

      {/* Messages Panel (Right) */}
      <div
        className={`${
          activeThread ? "flex" : "hidden sm:flex"
        } flex-1 flex-col bg-surface-card`}
      >
        {activeThread ? (
          <>
            {/* Header */}
            <div className="flex items-center justify-between border-b border-border-subtle px-4 sm:px-6 py-3.5 bg-surface-card shadow-2xs">
              <div className="flex items-center gap-3">
                <button
                  type="button"
                  onClick={onCloseThread}
                  className="sm:hidden flex items-center justify-center h-8 w-8 rounded-lg bg-surface-page border border-border-subtle text-text-secondary hover:text-action-primary transition cursor-pointer"
                  aria-label="Quay lại danh sách trò chuyện"
                >
                  ←
                </button>
                <div className="relative">
                  <ThreadPicture thread={activeThread}>
                    <div className="grid h-10 w-10 place-items-center rounded-full bg-gradient-to-br from-primary-600/10 to-primary-50 text-base font-bold text-action-primary shadow-2xs">
                      {activeThread.buyerId === currentUserId ? "🏪" : "👤"}
                    </div>
                  </ThreadPicture>
                  <span className="absolute bottom-0 right-0 h-2.5 w-2.5 rounded-full bg-success ring-2 ring-white" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-bold text-sm text-text-primary">
                      {activeThread.buyerId === currentUserId
                        ? sellerName(activeThread.sellerId)
                        : `Người mua (#${activeThread.buyerId.slice(0, 6)})`}
                    </span>
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-surface-success px-2 py-0.5 text-xs font-semibold text-text-success border border-border-success-subtle">
                      <span className="h-1.5 w-1.5 rounded-full bg-success" />
                      Trực tuyến
                    </span>
                  </div>
                  <div className="flex items-center gap-2 mt-0.5">
                    {activeThread.listingId ? (
                      <span className="text-xs font-medium">
                        <Link href={`/listing/${activeThread.listingId}`}>
                          📦{" "}
                          {activeThread.listingTitle ||
                            `Xem sản phẩm #${activeThread.listingId.slice(0, 8)}`}
                        </Link>
                      </span>
                    ) : (
                      <span className="text-xs text-text-disabled">
                        Cuộc trò chuyện trực tiếp 1:1
                      </span>
                    )}
                  </div>
                </div>
              </div>

              {activeThread.buyerId === currentUserId && (
                <span className="hidden md:inline-flex">
                  <Link
                    href={shopHref(
                      activeThread.sellerId,
                      shops[activeThread.sellerId]?.shopId,
                    )}
                    variant="outline"
                    size="xs"
                  >
                    🏪 Xem gian hàng
                  </Link>
                </span>
              )}
            </div>

            {/* Message Stream */}
            <div
              ref={messagesContainerRef}
              className="flex-1 space-y-3.5 overflow-y-auto p-4 sm:p-6 bg-surface-page/50"
            >
              {hasOlder && (
                <div className="flex flex-col items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="outline"
                    isLoading={loadingOlder}
                    onClick={onLoadOlder}
                  >
                    Xem tin nhắn cũ hơn
                  </Button>
                  {olderFailed && (
                    <p role="alert" className="text-xs text-danger">
                      Không tải được tin nhắn cũ hơn. Vui lòng thử lại.
                    </p>
                  )}
                </div>
              )}
              {messages.length === 0 ? (
                <div className="flex flex-col items-center justify-center h-full text-center p-8 max-w-sm mx-auto">
                  <div className="w-14 h-14 rounded-2xl bg-primary-100/80 text-action-primary grid place-items-center text-2xl mb-3 shadow-xs">
                    👋
                  </div>
                  <h3 className="text-sm font-bold text-text-primary mb-1">
                    Bắt đầu cuộc trò chuyện
                  </h3>
                  <p className="text-xs text-text-secondary leading-relaxed">
                    Hãy gửi lời chào hoặc chọn các câu hỏi mẫu bên dưới để trao
                    đổi với đối tác về sản phẩm, giao hàng và khuyến mãi.
                  </p>
                </div>
              ) : (
                messages.map((m) => {
                  const isMe = m.senderId === currentUserId;
                  const isListingCard = !m.erased && isListingCardMessage(m);
                  return (
                    <div
                      key={m.id}
                      className={`flex flex-col ${
                        isMe ? "items-end" : "items-start"
                      }`}
                    >
                      {!isMe && m.senderId === activeThread.sellerId && (
                        <span className="mb-1 px-1 text-xs font-semibold text-text-secondary">
                          {sellerName(m.senderId)}
                        </span>
                      )}
                      {isListingCard ? (
                        <NextLink
                          href={`/listing/${m.listingId}`}
                          className="max-w-bubble rounded-2xl border border-primary-600/30 bg-surface-card p-3 text-xs shadow-2xs transition hover:border-action-primary"
                        >
                          <span className="inline-flex items-center gap-1 rounded-full bg-primary-50 px-2 py-0.5 text-xs font-bold text-action-primary">
                            📦 Sản phẩm
                          </span>
                          <p className="mt-1.5 font-semibold text-text-primary">
                            {m.content ||
                              `Sản phẩm #${m.listingId.slice(0, 8)}`}
                          </p>
                          <span className="mt-1.5 inline-block text-xs font-semibold text-action-primary">
                            Xem chi tiết →
                          </span>
                        </NextLink>
                      ) : (
                        <div
                          className={`max-w-bubble rounded-2xl px-4 py-2.5 text-xs shadow-2xs leading-relaxed ${
                            isMe
                              ? "bg-action-primary text-text-inverse rounded-tr-xs"
                              : "bg-surface-card text-text-primary border border-neutral-200/80 rounded-tl-xs"
                          }`}
                        >
                          <p className="whitespace-pre-wrap font-normal">
                            {m.erased ? ERASED_MESSAGE : m.content}
                          </p>
                        </div>
                      )}
                      <span className="mt-1 text-xs text-text-disabled px-1 font-medium">
                        {m.createdAt}
                      </span>
                    </div>
                  );
                })
              )}
            </div>

            {/* ✨ AI Seller Copilot Quick Replies (from ai via the gateway) */}
            {isSeller && (
              <div className="px-4 py-2 bg-gradient-to-r from-primary-50/90 to-blue-50/60 border-t border-primary-100 flex items-center gap-2 overflow-x-auto text-xs [&::-webkit-scrollbar]:hidden [-ms-overflow-style:none] [scrollbar-width:none]">
                <button
                  type="button"
                  onClick={onLoadCopilot}
                  disabled={copilotLoading || copilotDisabled}
                  className="text-primary-900 font-bold shrink-0 flex items-center gap-1 hover:text-primary-700 disabled:opacity-50 cursor-pointer"
                  title="Gợi ý trả lời bằng AI"
                >
                  <span>
                    {copilotLoading ? "✨ Đang gợi ý..." : "✨ Gợi ý AI"}
                  </span>
                  <span className="text-primary-400">🔄</span>
                </button>
                {copilotReplies.map((sug) => (
                  <button
                    key={sug}
                    type="button"
                    onClick={() => onInsertSuggestion(sug)}
                    className="px-3 py-1 bg-surface-card hover:bg-primary-100/80 text-primary-700 border border-primary-200/90 rounded-full shrink-0 font-medium transition shadow-2xs hover:border-primary-300 cursor-pointer"
                  >
                    {sug}
                  </button>
                ))}
              </div>
            )}

            {/* 💬 Buyer quick-reply chips (built in, from chat) */}
            {!isSeller && quickReplies.length > 0 && (
              <div className="px-4 py-2 bg-surface-page border-t border-border-subtle flex items-center gap-2 overflow-x-auto text-xs [&::-webkit-scrollbar]:hidden [-ms-overflow-style:none] [scrollbar-width:none]">
                <span className="shrink-0 font-bold text-text-secondary">
                  Trả lời nhanh:
                </span>
                {quickReplies.map((qr) => (
                  <button
                    key={qr}
                    type="button"
                    onClick={() => onQuickReply(quickReplyText(qr))}
                    className="px-3 py-1 bg-surface-card hover:bg-primary-50 text-text-secondary border border-border-subtle rounded-full shrink-0 font-medium transition hover:border-action-primary cursor-pointer"
                  >
                    {quickReplyText(qr)}
                  </button>
                ))}
              </div>
            )}

            {/* Input Bar */}
            <form
              onSubmit={onSend}
              className="flex items-center gap-2 border-t border-border-subtle p-3 sm:p-4 bg-surface-card"
            >
              <div className="flex-1 relative flex items-center">
                <input
                  type="text"
                  value={text}
                  onChange={(e) => onComposerChange(e.target.value)}
                  placeholder="Nhập nội dung tin nhắn trao đổi..."
                  className="w-full rounded-xl border border-border-strong bg-neutral-50/50 px-4 py-2.5 text-xs text-text-primary placeholder-text-disabled focus:bg-surface-card focus:border-action-primary focus:ring-1 focus:ring-action-primary focus:outline-hidden transition"
                />
              </div>
              <button
                type="submit"
                disabled={sending || !text.trim()}
                className="rounded-xl bg-action-primary px-5 py-2.5 text-xs font-bold text-text-inverse shadow-sm hover:bg-action-primary-hover active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition flex items-center gap-1.5 cursor-pointer"
              >
                {sending ? (
                  <span>Đang gửi...</span>
                ) : (
                  <>
                    <span>Gửi</span>
                    <span>➤</span>
                  </>
                )}
              </button>
            </form>
          </>
        ) : (
          <div className="grid h-full place-items-center text-center text-xs text-text-disabled p-8">
            <div className="flex flex-col items-center gap-2">
              <span className="text-3xl">💬</span>
              <p className="font-semibold text-text-secondary">
                Hộp thư trò chuyện trực tiếp
              </p>
              <p className="text-text-disabled max-w-xs">
                Chọn một cuộc hội thoại từ danh sách bên trái để bắt đầu nhắn
                tin trao đổi.
              </p>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
