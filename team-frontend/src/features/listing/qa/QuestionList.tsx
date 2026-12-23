import { loginPath } from "@/features/auth/domain/returnUrlShared";
import { Link } from "@fe-platform/ui/adapters/Link";

import {
  type ViewQuestion,
  listQuestionsByListing,
} from "@/lib/gateway/engagement";
import { Avatar } from "@fe-platform/ui/adapters/Avatar";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { QAAnswerForm } from "./QAAnswerForm";

function QuestionItem({ question }: { question: ViewQuestion }) {
  return (
    <li
      data-testid="qa-item"
      className="space-y-4 rounded-2xl border border-border-subtle bg-surface-card p-5"
    >
      <div className="flex items-start gap-3">
        <Avatar name="Người mua" size="sm" />
        <div className="min-w-0 flex-1 break-words pt-1 text-sm font-semibold text-text-primary">
          {question.questionText}
        </div>
      </div>

      {question.answers.map((a) => (
        <div
          key={a.id}
          data-testid="qa-answer"
          className="ml-4 flex items-start gap-3 rounded-xl bg-surface-muted p-4 text-sm text-text-secondary"
        >
          <Avatar name={a.isShopReply ? "Shop" : "Người mua"} size="sm" />
          <div className="min-w-0 flex-1 space-y-2 break-words">
            {a.isShopReply && <Tag color="success">Shop</Tag>}
            <p>{a.answerText}</p>
          </div>
        </div>
      ))}

      <QAAnswerForm listingId={question.listingId} questionId={question.id} />
    </li>
  );
}

/** The questions of one listing, streamed in their own Suspense boundary. */
export async function QuestionList({
  listingId,
  loggedIn,
}: {
  listingId: string;
  loggedIn: boolean;
}) {
  const questions = await listQuestionsByListing(listingId);

  if (questions.length === 0) {
    return (
      <div data-testid="qa-empty">
        <Empty
          description="Chưa có câu hỏi nào. Hãy là người đầu tiên hỏi shop!"
          action={
            loggedIn ? (
              <Link href="#qa-ask" variant="outline" size="sm">
                Đặt câu hỏi
              </Link>
            ) : (
              <Link
                href={loginPath(`/listing/${listingId}`)}
                variant="outline"
                size="sm"
              >
                Đăng nhập để hỏi
              </Link>
            )
          }
        />
      </div>
    );
  }

  return (
    <ul className="space-y-4">
      {questions.map((q) => (
        <QuestionItem key={q.id} question={q} />
      ))}
    </ul>
  );
}
