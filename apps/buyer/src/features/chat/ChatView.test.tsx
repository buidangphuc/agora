import { render, screen } from "@testing-library/react";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";

import type { ViewChatMessage, ViewChatThread } from "@/lib/gateway/chat";
import { MessageType } from "@fe-platform/contract/platform/chat/v1/chat_pb";
import { ChatView } from "./ChatView";

const thread: ViewChatThread = {
  id: "t1",
  buyerId: "buyer-1",
  sellerId: "seller-abcdef",
  listingId: "",
  listingTitle: "",
  listingImageUrl: "",
  lastMessageText: "hi",
  lastMessageAt: "",
  unreadCountBuyer: 0,
  unreadCountSeller: 0,
  createdAt: "",
  updatedAt: "",
};

const message: ViewChatMessage = {
  id: "m1",
  threadId: "t1",
  senderId: "seller-abcdef",
  senderName: "Nguyễn Văn An",
  content: "Dạ còn ạ",
  createdAt: "",
  messageType: MessageType.TEXT,
  listingId: "",
  payload: "",
};

const noop = vi.fn();

function view(
  shops: Record<string, { shopId: string; name: string }>,
  search: ViewChatMessage[] = [],
) {
  return render(
    <ChatView
      threads={[thread]}
      activeThread={thread}
      messages={[message]}
      shops={shops}
      hasOlder={false}
      loadingOlder={false}
      olderFailed={false}
      currentUserId="buyer-1"
      isSeller={false}
      text=""
      sending={false}
      searchFilter={search.length > 0 ? "còn" : ""}
      searchResults={search}
      searching={false}
      copilotReplies={[]}
      copilotLoading={false}
      quickReplies={[]}
      messagesContainerRef={createRef<HTMLDivElement>()}
      onSearchFilterChange={noop}
      onSelectSearchResult={noop}
      onSelectThread={noop}
      onLoadOlder={noop}
      onCloseThread={noop}
      onLoadCopilot={noop}
      onInsertSuggestion={noop}
      onQuickReply={noop}
      onComposerChange={noop}
      onSend={noop}
    />,
  );
}

describe("ChatView shop names", () => {
  it("names the seller by the shop", () => {
    view({ "seller-abcdef": { shopId: "sh1", name: "Tiệm An Nhiên" } });
    expect(screen.getAllByText("Tiệm An Nhiên")).toHaveLength(3);
    expect(screen.queryByText("Nguyễn Văn An")).toBeNull();
    expect(
      screen.getByRole("link", { name: "🏪 Xem gian hàng" }),
    ).toHaveAttribute("href", "/shop/sh1");
  });

  it("falls back to the owner id without a shop", () => {
    view({});
    expect(screen.getAllByText("Shop #seller")).toHaveLength(3);
    expect(screen.queryByText("Nguyễn Văn An")).toBeNull();
    expect(
      screen.getByRole("link", { name: "🏪 Xem gian hàng" }),
    ).toHaveAttribute("href", "/shop/seller-abcdef");
  });

  it("does not show the profile name on a search hit of an unlisted thread", () => {
    view({}, [{ ...message, threadId: "t-older", senderId: "other-123456" }]);
    expect(screen.getByText("Người dùng #other-")).toBeInTheDocument();
    expect(screen.queryByText("Nguyễn Văn An")).toBeNull();
  });

  it("names a known shop on a search hit of an unlisted thread", () => {
    view({ "seller-abcdef": { shopId: "sh1", name: "Tiệm An Nhiên" } }, [
      { ...message, threadId: "t-older" },
    ]);
    expect(screen.queryByText("Nguyễn Văn An")).toBeNull();
    expect(screen.getAllByText("Tiệm An Nhiên")).toHaveLength(3);
  });
});
