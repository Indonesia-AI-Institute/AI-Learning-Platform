"use client";

import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { CompleteTaskDialog } from "@/components/tasks/CompleteTaskDialog";
import { useOpenChat } from "@/hooks/useTaskChat";
import { getErrorMessage } from "@/lib/errors";
import { chatsOpenOn } from "@/lib/studentChats";
import {
  CHAT_ACTION, STATUS_LABEL, STATUS_VARIANT, canComplete, canOpenChat,
} from "@/lib/taskStatus";
import type { Task } from "@/types/task.types";

/** A student's status chip (S-4). */
export function TaskStatusChip({ task }: { task: Task }) {
  if (!task.my_status) return null;
  return <Badge variant={STATUS_VARIANT[task.my_status]}>{STATUS_LABEL[task.my_status]}</Badge>;
}

/**
 * A student's actions on a task by status (S-5): Start chat, Continue chat
 * with Complete task, or View chat. A student who never started gets no
 * chat once the task ended (PRD p.7). In an Upcoming class, Start chat is
 * disabled with "Chats open on <start date>" (SS-1).
 */
export function TaskChatActions({ task, opensOn }: { task: Task; opensOn?: string | null }) {
  const open = useOpenChat(task.id);
  const [confirming, setConfirming] = useState(false);
  const status = task.my_status ?? "not_started";
  const openable = canOpenChat(status, task.my_chat_id, task.ended);

  return (
    <div className="flex flex-col items-end gap-1" onClick={(e) => e.stopPropagation()}>
      <div className="flex items-center gap-2">
        {canComplete(status) && task.my_chat_id && (
          <Button variant="secondary" className="border-[#BFCCA6] text-success hover:bg-success-soft" onClick={() => setConfirming(true)}>
            Complete task
          </Button>
        )}
        {opensOn ? (
          <>
            <span className="text-xs text-muted-foreground">{chatsOpenOn(opensOn)}</span>
            <Button disabled>{CHAT_ACTION[status]}</Button>
          </>
        ) : openable ? (
          <Button variant={status === "not_started" ? "default" : "secondary"} disabled={open.isPending} onClick={() => open.mutate()}>
            {open.isPending ? "Opening..." : CHAT_ACTION[status]}
          </Button>
        ) : (
          <span className="text-xs text-muted-foreground">This task has ended</span>
        )}
      </div>
      {open.isError && (
        <p role="alert" className="text-xs text-destructive">
          {getErrorMessage(open.error, "The chat could not be opened. Try again.")}
        </p>
      )}
      {task.my_chat_id && (
        <CompleteTaskDialog chatId={task.my_chat_id} open={confirming} onOpenChange={setConfirming} />
      )}
    </div>
  );
}
