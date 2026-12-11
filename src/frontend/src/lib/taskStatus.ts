import type { ChatStatus } from "@/types/chat.types";

/** The status chip (PRD S-4). */
export const STATUS_LABEL: Record<ChatStatus, string> = {
  not_started: "Not started",
  in_progress: "In progress",
  completed: "Completed",
};

export const STATUS_VARIANT: Record<ChatStatus, "neutral" | "accent" | "success"> = {
  not_started: "neutral",
  in_progress: "accent",
  completed: "success",
};

/** The row's chat action by status (PRD S-5). */
export const CHAT_ACTION: Record<ChatStatus, string> = {
  not_started: "Start chat",
  in_progress: "Continue chat",
  completed: "View chat",
};

/** Complete task shows only on In progress tasks (SS-4). */
export const canComplete = (status: ChatStatus | undefined): boolean =>
  status === "in_progress";

/**
 * Start chat is refused once the task ended when the student has no chat
 * (PRD p.7: they stay Not started and get no chat).
 */
export const canOpenChat = (
  status: ChatStatus | undefined,
  chatId: string | undefined,
  ended: boolean | undefined
): boolean => !(status === "not_started" && ended && !chatId);

/** The confirmation of Complete task (S-6, SS-4). */
export const COMPLETE_CONFIRM =
  "Complete this task? Your chat stays readable but takes no new messages.";
