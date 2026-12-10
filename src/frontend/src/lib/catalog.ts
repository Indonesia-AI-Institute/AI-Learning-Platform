import type { AdminClass, ClassState } from "@/types/catalog.types";

// Pure helpers for the admin classes screens.

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const pad = (n: number) => String(n).padStart(2, "0");

/** "13 Jul 2026, 07:30" in the viewer's time zone; "Not set" for null. */
export function formatDateTime(iso: string | null): string {
  if (!iso) return "Not set";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "Not set";
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** "2 Jul 2026". */
export function formatDate(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}`;
}

/** An ISO time as a datetime-local input value (local time, minutes). */
export function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A datetime-local input value as an ISO time; null when empty or invalid. */
export function fromLocalInput(value: string): string | null {
  if (!value) return null;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

/** "471 KB", "3.2 MB": at least 1 KB, as the design shows sizes. */
export function formatBytes(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

function includesTerm(term: string, ...fields: (string | null | undefined)[]): boolean {
  const t = term.trim().toLowerCase();
  if (!t) return true;
  return fields.some((f) => (f ?? "").toLowerCase().includes(t));
}

export const matchesClass = (c: AdminClass, term: string) =>
  includesTerm(term, c.name, c.description, c.code, c.owner.full_name);

// ---- class dates (PRD p.6: plain dates, states in Asia/Jakarta)

/** "2026-12-01" as "1 Dec 2026"; "" when not a date. */
/** The default name of a copy (PRD TS-2, AS-5), cut to the 80-character limit. */
export function copyName(name: string): string {
  return Array.from(`Copy of ${name}`).slice(0, 80).join("").trimEnd();
}

/** What a copy brings and what it leaves (PRD p.6, TS-2; D-017 point 2). */
export function copyNote(source: Pick<AdminClass, "task_count" | "material_count">): string {
  return `Copies the description, ${plural(source.task_count, "task")} with their tutor agents and `
    + `${plural(source.material_count, "file")}. Due dates are cleared. Students, invitation codes, chats and `
    + "ICAP results are not copied.";
}

export function formatDay(day: string | null): string {
  const m = day ? /^(\d{4})-(\d{2})-(\d{2})$/.exec(day) : null;
  if (!m) return "";
  return `${Number(m[3])} ${MONTHS[Number(m[2]) - 1]} ${m[1]}`;
}

/** Today in Asia/Jakarta as YYYY-MM-DD, the day class states are decided on. */
export function jakartaToday(now = new Date()): string {
  const wib = new Date(now.getTime() + 7 * 60 * 60 * 1000);
  return wib.toISOString().slice(0, 10);
}

// PRD C-1: 8 characters, uppercase letters and digits without 0, O, 1, I.
const INVITE_ALPHABET = /^[ABCDEFGHJKLMNPQRSTUVWXYZ2-9]{8}$/;

/** A typed code in the API's form (any case, spaces and dashes ignored); "" if it cannot be one. */
export function normalizeInviteCode(raw: string): string {
  const s = raw.replace(/[\s-]/g, "").toUpperCase();
  return INVITE_ALPHABET.test(s) ? s : "";
}

const DUE_DAY = new Intl.DateTimeFormat("en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "Asia/Jakarta" });
const YEAR = new Intl.DateTimeFormat("en-GB", { year: "numeric", timeZone: "Asia/Jakarta" });

/**
 * A due date as the PRD shows it, with the weekday ("Mon 21 Dec"), in
 * Asia/Jakarta; the year is added when it is not this year. "" for none.
 */
export function formatDue(iso: string | null, now = new Date()): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const day = DUE_DAY.format(d).replace(",", "");
  const year = YEAR.format(d);
  return year === YEAR.format(now) ? day : `${day} ${year}`;
}

/** A due day (YYYY-MM-DD) as the API stores it: 23:59 that day in
 *  Asia/Jakarta (D-012). null for no due date. */
export function dueFromDay(day: string): string | null {
  return /^\d{4}-\d{2}-\d{2}$/.test(day) ? new Date(`${day}T23:59:00+07:00`).toISOString() : null;
}

/** The Asia/Jakarta day of a stored due date, for a date input; "" for none. */
export function dayFromDue(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : jakartaToday(d);
}

export const CLASS_STATE_LABEL: Record<ClassState, string> = {
  upcoming: "Upcoming",
  active: "Active",
  ended: "Ended",
};

export { includesTerm };

// ---- materials

export const MAX_MATERIAL_BYTES = 25 * 1024 * 1024;
// PRD p.7: PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG.
export const MATERIAL_TYPES = ["pdf", "docx", "pptx", "xlsx", "txt", "png", "jpg", "jpeg"] as const;
export const MATERIAL_ACCEPT = MATERIAL_TYPES.map((t) => `.${t}`).join(",");

/** The coloured type chip of a file row (the design's colours; XLSX and images use the palette's green and accent). */
export const MATERIAL_BADGE: Record<string, string> = {
  pdf: "bg-[#FBE3E0] text-[#8A2A1F]",
  docx: "bg-[#E3EAF6] text-[#2A4A7F]",
  pptx: "bg-[#F6E7BF] text-[#6B4A00]",
  xlsx: "bg-success-soft text-success",
  txt: "bg-neutral-soft text-ink-body",
  png: "bg-accent text-accent-foreground",
  jpg: "bg-accent text-accent-foreground",
};

export function fileType(name: string): string {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
}

export interface StagedFile {
  file: File;
  ok: boolean;
  /** Why the file will be skipped; null when it is ready. */
  reason: string | null;
}

/** Checks each picked file the way the API will, before anything is sent. */
export function stageFiles(files: File[]): StagedFile[] {
  return files.map((file) => {
    const ext = fileType(file.name);
    if (!(MATERIAL_TYPES as readonly string[]).includes(ext)) {
      return { file, ok: false, reason: "Files must be PDF, DOCX, PPTX, XLSX, TXT, PNG or JPG" };
    }
    if (file.size === 0) return { file, ok: false, reason: "The file is empty" };
    if (file.size > MAX_MATERIAL_BYTES) return { file, ok: false, reason: "Files must be 25 MB or smaller" };
    return { file, ok: true, reason: null };
  });
}

// ---- ICAP

export const ICAP_LEVELS = [
  { key: "interactive", letter: "I", name: "Interactive", bar: "bg-primary" },
  { key: "constructive", letter: "C", name: "Constructive", bar: "bg-[#8FAA5C]" },
  { key: "active", letter: "A", name: "Active", bar: "bg-[#E3BC52]" },
  { key: "passive", letter: "P", name: "Passive", bar: "bg-[#CFC8CF]" },
] as const;
