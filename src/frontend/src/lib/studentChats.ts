import type { ChatSession } from "@/types/chat.types";
import type { Task } from "@/types/task.types";

/** One row of a class's My chats tab (PRD S-8). */
export interface MyChatRow {
  id: string;
  task: string;
  lastActive: string;
}

const LAST = new Intl.DateTimeFormat("en-GB", {
  weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", hour12: false, timeZone: "Asia/Jakarta",
});

/** "Mon 12 Oct, 16:20" in Asia/Jakarta. */
export function formatLastActive(iso: string): string {
  const parts = Object.fromEntries(LAST.formatToParts(new Date(iso)).map((p) => [p.type, p.value]));
  return `${parts.weekday} ${parts.day} ${parts.month}, ${parts.hour}:${parts.minute}`;
}

/**
 * The student's chats on this class's tasks, most recently active first,
 * matching the search on the task title.
 */
export function myChatRows(sessions: ChatSession[], tasks: Pick<Task, "id" | "title">[], term: string): MyChatRow[] {
  const titles = new Map(tasks.map((t) => [t.id, t.title]));
  const needle = term.trim().toLowerCase();
  return sessions
    .filter((s) => titles.has(s.task_id))
    .map((s) => ({ id: s.id, task: s.task_title ?? titles.get(s.task_id) ?? "", at: s.updated_at ?? s.created_at }))
    .filter((r) => !needle || r.task.toLowerCase().includes(needle))
    .sort((a, b) => b.at.localeCompare(a.at))
    .map((r) => ({ id: r.id, task: r.task, lastActive: formatLastActive(r.at) }));
}
