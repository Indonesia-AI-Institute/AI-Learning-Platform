import type { ChatSession } from "@/types/chat.types";
import type { Task } from "@/types/task.types";

/** One row of a class's My chats tab (PRD S-8). */
export interface MyChatRow {
  id: string;
  task: string;
  /** The student's messages in the chat (S-8, D-031 Q-4). */
  prompts: number;
  lastActive: string;
}

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTH_NAMES = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/**
 * The note on a task of an Upcoming class (PRD SS-1): "Chats open on Mon
 * 4 Jan", the API's wording for the same refusal. The start is a plain
 * YYYY-MM-DD day.
 */
export function chatsOpenOn(startDate: string): string {
  const [y, m, d] = startDate.split("-").map(Number);
  const day = new Date(Date.UTC(y, m - 1, d));
  return `Chats open on ${WEEKDAYS[day.getUTCDay()]} ${d} ${MONTH_NAMES[m - 1]}`;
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
    .map((s) => ({
      id: s.id, task: s.task_title ?? titles.get(s.task_id) ?? "", prompts: s.prompts_count ?? 0, at: s.updated_at ?? s.created_at,
    }))
    .filter((r) => !needle || r.task.toLowerCase().includes(needle))
    .sort((a, b) => b.at.localeCompare(a.at))
    .map((r) => ({ id: r.id, task: r.task, prompts: r.prompts, lastActive: formatLastActive(r.at) }));
}
