"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useState } from "react";

import type { BlindTaskView } from "@/lib/gateway/eval";
import { Button } from "@fe-platform/ui/adapters/Button";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

import { submitLabelAction } from "./labelActions";

type Verdict = "pass" | "fail";

export function LabelTask({
  task: initialTask,
}: {
  task: BlindTaskView | null;
  remaining?: number;
}) {
  const router = useRouter();
  const [task, setTask] = useState(initialTask);
  const [seenId, setSeenId] = useState(initialTask?.taskId ?? null);
  const [verdict, setVerdict] = useState<Verdict | "">("");
  const [critique, setCritique] = useState("");
  const [editedAnswer, setEditedAnswer] = useState("");
  const [error, setError] = useState("");
  const { isRunning: busy, run } = useAsyncAction();

  if ((initialTask?.taskId ?? null) !== seenId) {
    setSeenId(initialTask?.taskId ?? null);
    setTask(initialTask);
    setVerdict("");
    setCritique("");
    setEditedAnswer("");
  }

  if (!task) {
    return (
      <main className="mx-auto w-full max-w-page px-4 py-10">
        <PageHeader app="work" title="Hết việc cần gán nhãn" />
        <p className="mt-2">Cảm ơn bạn. Hiện không còn nhiệm vụ nào.</p>
      </main>
    );
  }

  async function submit() {
    if (!task || !verdict) return;
    const current = task;
    const chosen = verdict;
    await run(async () => {
      setError("");
      try {
        const res = await submitLabelAction({
          taskId: current.taskId,
          verdict: chosen,
          critique,
          editedAnswer,
        });
        if (res.ok) {
          setTask(res.data.task);
          setVerdict("");
          setCritique("");
          setEditedAnswer("");
        } else {
          setError(res.error);
          if (res.next) {
            setTask(res.next.task);
            setSeenId(res.next.task?.taskId ?? null);
            setVerdict("");
            setCritique("");
            setEditedAnswer("");
          }
          if (res.code === "task_gone") router.refresh();
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setError("Không gửi được nhãn. Vui lòng thử lại.");
      }
    });
  }

  return (
    <main className="mx-auto w-full max-w-page space-y-4 px-4 py-10">
      <PageHeader app="work" title="Gán nhãn" />
      <section>
        <h2 className="font-semibold">Ngữ cảnh</h2>
        <p className="whitespace-pre-wrap">{task.context}</p>
      </section>
      <section>
        <h2 className="font-semibold">Câu hỏi</h2>
        <p className="whitespace-pre-wrap">{task.question}</p>
      </section>
      <section>
        <h2 className="font-semibold">Câu trả lời</h2>
        <p className="whitespace-pre-wrap">{task.answer}</p>
      </section>
      {task.cards.length > 0 && (
        <ul className="space-y-2">
          {task.cards.map((c) => (
            <li
              key={`${c.title}|${c.imageUrl}|${c.price}`}
              className="flex items-center gap-3"
            >
              {c.imageUrl ? <img src={c.imageUrl} alt="" width={48} /> : null}
              <span>{c.title}</span>
              <span>
                {c.price} {c.currency}
              </span>
            </li>
          ))}
        </ul>
      )}
      <fieldset className="flex gap-4">
        <legend className="font-semibold">Kết quả</legend>
        <label>
          <input
            type="radio"
            name="verdict"
            value="pass"
            checked={verdict === "pass"}
            onChange={() => setVerdict("pass")}
          />{" "}
          Đạt
        </label>
        <label>
          <input
            type="radio"
            name="verdict"
            value="fail"
            checked={verdict === "fail"}
            onChange={() => setVerdict("fail")}
          />{" "}
          Không đạt
        </label>
      </fieldset>
      <label className="block">
        Nhận xét
        <textarea
          className="mt-1 w-full border"
          value={critique}
          onChange={(e) => setCritique(e.target.value)}
        />
      </label>
      <label className="block">
        Câu trả lời chỉnh sửa
        <textarea
          className="mt-1 w-full border"
          value={editedAnswer}
          onChange={(e) => setEditedAnswer(e.target.value)}
        />
      </label>
      {error ? <p role="alert">{error}</p> : null}
      <Button type="button" disabled={!verdict || busy} onClick={submit}>
        Gửi nhãn
      </Button>
    </main>
  );
}
