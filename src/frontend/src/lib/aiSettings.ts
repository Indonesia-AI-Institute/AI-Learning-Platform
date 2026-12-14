import type {
  AdminSettings,
  AdminSettingsSave,
  AIConnection,
  ConnectionRequest,
  ConnectionStatus,
  ConnectionType,
} from "@/types/aiSettings.types";

// Admin Settings' rules, mirroring the API (PRD P-1..P-5, D-027): the API
// checks them again and its message wins.

export const CONNECTION_TYPES: { value: ConnectionType; label: string }[] = [
  { value: "openai", label: "OpenAI" },
  { value: "gemini", label: "Gemini" },
  { value: "claude", label: "Claude" },
  { value: "openrouter", label: "OpenRouter" },
  { value: "compatible", label: "OpenAI compatible" },
];

export const TYPE_LABEL: Record<ConnectionType, string> = Object.fromEntries(
  CONNECTION_TYPES.map((t) => [t.value, t.label])
) as Record<ConnectionType, string>;

/** The address each type uses when Base URL is left empty. */
export const DEFAULT_BASE_URL: Record<ConnectionType, string> = {
  openai: "https://api.openai.com/v1",
  gemini: "https://generativelanguage.googleapis.com/v1beta/openai",
  claude: "https://api.anthropic.com",
  openrouter: "https://openrouter.ai/api/v1",
  compatible: "",
};

export const STATUS: Record<ConnectionStatus, { label: string; variant: "success" | "error" | "neutral" }> = {
  connected: { label: "Connected", variant: "success" },
  unreachable: { label: "Unreachable", variant: "error" },
  not_tested: { label: "Not tested", variant: "neutral" },
};

export const MAX_NAME = 60;
export const MAX_MODEL_ID = 200;
export const MAX_PROMPT = 20_000;
export const MIN_TOKENS = 256;
export const MAX_TOKENS = 8192;

export const MSG = {
  name: "Give the connection a name.",
  nameLen: "The name can be at most 60 characters.",
  nameTaken: "A connection with this name already exists.",
  key: "Enter the API key.",
  base: "A base URL is required for this type.",
  baseURL: "Enter a full address, such as https://api.example.com/v1.",
  temperature: "Temperature must be between 0 and 1.",
  maxTokens: "Max output tokens must be between 256 and 8,192.",
  model: "Enter the model ID.",
  modelLen: "The model ID can be at most 200 characters.",
  chooseConn: "Choose a provider connection.",
  prompt: "The prompt cannot be empty.",
  promptLen: "The prompt can be at most 20,000 characters.",
} as const;

export interface ConnectionForm {
  type: ConnectionType;
  name: string;
  apiKey: string;
  baseUrl: string;
}

export type ConnectionErrors = Partial<Record<"name" | "apiKey" | "baseUrl", string>>;

/**
 * The add or edit modal's rules (PRD p.31). `others` are the names of the
 * other connections; `storedKey` says the edited connection has a key.
 */
export function connectionErrors(f: ConnectionForm, others: string[], storedKey: boolean): ConnectionErrors {
  const e: ConnectionErrors = {};
  const name = f.name.trim();
  if (!name) e.name = MSG.name;
  else if ([...name].length > MAX_NAME) e.name = MSG.nameLen;
  else if (others.some((o) => o.toLowerCase() === name.toLowerCase())) e.name = MSG.nameTaken;
  if (!f.apiKey.trim() && !storedKey && f.type !== "compatible") e.apiKey = MSG.key;
  const base = f.baseUrl.trim();
  if (!base) {
    if (f.type === "compatible") e.baseUrl = MSG.base;
  } else if (!/^https?:\/\/[^/\s@]+/i.test(base)) {
    // https:// or an internal host's http:// is the API's call (D-027 Q-4).
    e.baseUrl = MSG.baseURL;
  }
  return e;
}

export function connectionRequest(f: ConnectionForm): ConnectionRequest {
  return { type: f.type, name: f.name.trim(), api_key: f.apiKey.trim() || null, base_url: f.baseUrl.trim() || null };
}

/** The form for a connection: the stored address shows only when it is not the type's default. */
export function connectionForm(c?: AIConnection): ConnectionForm {
  if (!c) return { type: "openai", name: "", apiKey: "", baseUrl: "" };
  return { type: c.type, name: c.name, apiKey: "", baseUrl: c.base_url === DEFAULT_BASE_URL[c.type] ? "" : c.base_url };
}

/** P-3: the remove dialog's refusal, naming what uses the connection. */
export function inUseMessage(c: AIConnection): string {
  const jobs = c.used_by.length < 2 ? c.used_by.join("") : `${c.used_by.slice(0, -1).join(", ")} and ${c.used_by.at(-1)}`;
  return `${c.name} is used by the ${jobs}. Choose another connection for that job and save first.`;
}

// ---- the Settings draft ----

export interface JobDraft {
  connectionId: string;
  model: string;
}

export interface SettingsDraft {
  requireLiteracyTest: boolean;
  chat: JobDraft & { temperature: string; maxTokens: string; multimodal: boolean };
  icap: JobDraft & { prompt: string };
  essay: JobDraft & { prompt: string };
}

export function draftFrom(s: AdminSettings): SettingsDraft {
  const job = (j: { connection_id: string | null; model: string | null }) => ({
    connectionId: j.connection_id ?? "",
    model: j.model ?? "",
  });
  return {
    requireLiteracyTest: s.general.require_literacy_test,
    chat: { ...job(s.chat), temperature: String(s.chat.temperature), maxTokens: String(s.chat.max_tokens), multimodal: s.chat.multimodal },
    icap: { ...job(s.icap), prompt: s.icap.prompt },
    essay: { ...job(s.essay), prompt: s.essay.prompt },
  };
}

function sameJob(a: JobDraft, b: JobDraft) {
  return a.connectionId === b.connectionId && a.model.trim() === b.model.trim();
}

/** Which sections differ from what is saved. */
export function changedSections(draft: SettingsDraft, saved: SettingsDraft) {
  return {
    general: draft.requireLiteracyTest !== saved.requireLiteracyTest,
    chat:
      !sameJob(draft.chat, saved.chat) ||
      Number(draft.chat.temperature) !== Number(saved.chat.temperature) ||
      Number(draft.chat.maxTokens) !== Number(saved.chat.maxTokens) ||
      draft.chat.multimodal !== saved.chat.multimodal,
    icap: !sameJob(draft.icap, saved.icap) || draft.icap.prompt !== saved.icap.prompt,
    essay: !sameJob(draft.essay, saved.essay) || draft.essay.prompt !== saved.essay.prompt,
  };
}

export function isDirty(draft: SettingsDraft, saved: SettingsDraft): boolean {
  return Object.values(changedSections(draft, saved)).some(Boolean);
}

export type DraftErrors = Partial<
  Record<"chat.connection" | "chat.model" | "chat.temperature" | "chat.maxTokens" | `${"icap" | "essay"}.${"connection" | "model" | "prompt"}`, string>
>;

function jobErrors(prefix: "chat" | "icap" | "essay", j: JobDraft, e: DraftErrors) {
  const model = j.model.trim();
  if (j.connectionId && !model) e[`${prefix}.model`] = MSG.model;
  else if ([...model].length > MAX_MODEL_ID) e[`${prefix}.model`] = MSG.modelLen;
  if (!j.connectionId && model) e[`${prefix}.connection`] = MSG.chooseConn;
}

/** P-4 and P-5's limits, checked before Save changes. */
export function draftErrors(d: SettingsDraft): DraftErrors {
  const e: DraftErrors = {};
  jobErrors("chat", d.chat, e);
  const t = d.chat.temperature.trim() === "" ? NaN : Number(d.chat.temperature);
  if (!(t >= 0 && t <= 1)) e["chat.temperature"] = MSG.temperature;
  const n = d.chat.maxTokens.trim() === "" ? NaN : Number(d.chat.maxTokens);
  if (!Number.isInteger(n) || n < MIN_TOKENS || n > MAX_TOKENS) e["chat.maxTokens"] = MSG.maxTokens;
  for (const k of ["icap", "essay"] as const) {
    jobErrors(k, d[k], e);
    if (!d[k].prompt.trim()) e[`${k}.prompt`] = MSG.prompt;
    else if ([...d[k].prompt].length > MAX_PROMPT) e[`${k}.prompt`] = MSG.promptLen;
  }
  return e;
}

/** The Save changes body: only the sections that changed. */
export function saveBody(draft: SettingsDraft, saved: SettingsDraft): AdminSettingsSave {
  const changed = changedSections(draft, saved);
  const job = (j: JobDraft) => ({ connection_id: j.connectionId || null, model: j.model.trim() || null });
  const body: AdminSettingsSave = {};
  if (changed.general) body.general = { require_literacy_test: draft.requireLiteracyTest };
  if (changed.chat) {
    body.chat = {
      ...job(draft.chat),
      temperature: Number(draft.chat.temperature),
      max_tokens: Number(draft.chat.maxTokens),
      multimodal: draft.chat.multimodal,
    };
  }
  for (const k of ["icap", "essay"] as const) {
    if (changed[k]) body[k] = { ...job(draft[k]), prompt: draft[k].prompt };
  }
  return body;
}

/** "1,234 characters" */
export function characters(text: string): string {
  const n = [...text].length;
  return `${n.toLocaleString("en-US")} ${n === 1 ? "character" : "characters"}`;
}
