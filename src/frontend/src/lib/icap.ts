import type { ClassifierFilter, IcapLevel, IcapStatus } from "@/types/icap.types";

// ICAP levels as the PRD names and colours them (p.25), highest first,
// which is also the order of the revision radios (I-9).
export const ICAP_LEVEL_STYLES: { level: IcapLevel; name: string; badge: string }[] = [
  { level: "interactive", name: "Interactive", badge: "bg-[#F3E6F2] text-[#5A1B57]" },
  { level: "constructive", name: "Constructive", badge: "bg-[#E6ECDA] text-[#4A5A30]" },
  { level: "active", name: "Active", badge: "bg-[#F6E7BF] text-[#6B4A00]" },
  { level: "passive", name: "Passive", badge: "bg-[#EDE8ED] text-[#55505A]" },
];

export const PENDING_BADGE = "bg-neutral-soft text-[#55505A]";

export function levelName(level: IcapLevel | null): string {
  return ICAP_LEVEL_STYLES.find((l) => l.level === level)?.name ?? "Pending";
}

export function levelBadge(level: IcapLevel | null): string {
  return ICAP_LEVEL_STYLES.find((l) => l.level === level)?.badge ?? PENDING_BADGE;
}

/** The AI status dot and text colour (design: amber Pending, green Ready). */
export function statusTone(status: IcapStatus): { dot: string; text: string } {
  return status === "Ready"
    ? { dot: "bg-[#788C5D]", text: "text-[#4A5A30]" }
    : { dot: "bg-[#C08A1A]", text: "text-[#6B4A00]" };
}

// The classifier filter (PRD "Chats tab filters": All, AI, Teacher; a
// pending chat counts as AI, I-4). Labels follow the design.
export const CLASSIFIER_OPTIONS: { value: ClassifierFilter; label: string }[] = [
  { value: "all", label: "All classifiers" },
  { value: "ai", label: "Classified by AI" },
  { value: "teacher", label: "Revised by teacher" },
];

export const CHAT_PAGE_SIZES = [10, 20, 50];

// Revision rules (PRD): a level and a reason of 10 to 500 characters,
// with the API's messages (`service/chat_review.go`).
export const REVISION_REASON_MIN = 10;
export const REVISION_REASON_MAX = 500;
export const MSG_CHOOSE_LEVEL = "Choose a level.";
export const MSG_REVISION_REASON = "Enter a reason of 10 to 500 characters.";

export function revisionError(level: IcapLevel | "", reason: string): string | null {
  if (!level) return MSG_CHOOSE_LEVEL;
  const n = [...reason.trim()].length;
  if (n < REVISION_REASON_MIN || n > REVISION_REASON_MAX) return MSG_REVISION_REASON;
  return null;
}

export const MSG_AI_PENDING = "The AI has not finished classifying this chat yet. Results appear here when it is ready.";
export const MSG_NOT_REVISED = "Not revised. The AI classification stands.";
export const MSG_RUNNING = "Classification is running in the background.";
export const MSG_NO_CHATS = "No chats yet. Chats appear here once students start a task.";
export const MSG_NO_MATCH = "No chats match these filters.";
