import { Chat } from "@/features/chat/Chat";
import {
  type ThreadMessagesPage,
  type ViewChatThread,
  getThreadMessages,
  listThreads,
} from "@/lib/gateway/chat";
import { getPrincipal } from "@/lib/gateway/session";
import { batchGetShops } from "@/lib/gateway/shops";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const dynamic = "force-dynamic";

export default async function ChatPage(props: {
  searchParams?: Promise<{ thread?: string }>;
}) {
  const searchParams = await props.searchParams;
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/chat", searchParams);

  const threads = await listThreads();
  const shops = Object.fromEntries(
    await batchGetShops(threads.map((t) => t.sellerId)),
  );
  const targetId =
    searchParams?.thread || (threads.length > 0 ? threads[0].id : undefined);

  let activeThread: ViewChatThread | undefined;
  let newest: ThreadMessagesPage = { messages: [], olderCursor: "" };

  if (targetId) {
    activeThread = threads.find((t) => t.id === targetId);
    try {
      newest = await getThreadMessages(targetId);
    } catch {
      // User unauthorized or thread not found: fallback gracefully
      activeThread = undefined;
      newest = { messages: [], olderCursor: "" };
    }
  }

  return (
    <section className="py-4">
      <Chat
        threads={threads}
        activeThread={activeThread}
        initialMessages={newest.messages}
        initialOlderCursor={newest.olderCursor}
        currentUserId={me.id}
        shops={shops}
      />
    </section>
  );
}
