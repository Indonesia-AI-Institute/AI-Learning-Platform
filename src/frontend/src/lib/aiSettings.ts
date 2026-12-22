import type {
  AdminSettings,
  AdminSettingsSave,
  AIConnection,
  ConnectionRequest,
  ConnectionStatus,
  ConnectionType,
  FetchMode,
  ReaderService,
  SearchProvider,
  WebFetchSave,
  WebSearchSave,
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
  // Web search and fetch (P-6, P-7, D-035), mirroring service/web_settings.go.
  webResults: "Results per search must be between 1 and 10.",
  webTimeout: "Timeout must be between 1 and 30 seconds.",
  webMaxMB: "Max page size must be between 1 and 5 MB.",
  webURL: "Enter the instance URL.",
  webURLFull: "Enter a full address, such as https://search.example.com.",
  webEngineID: "Enter the search engine ID.",
  webReaderKey: "Enter the service API key.",
  webDomain: "Enter one domain per line, such as example.com.",
  webDomains: "Enter at most 200 domains.",
  webSearchOff: "Turn on web search first.",
  webFetchOff: "Turn on web fetch first.",
  webURLFirst: "Enter the instance URL first.",
  webTestURL: "Enter a full URL starting with https://.",
} as const;

export const SEARCH_PROVIDERS: { value: SearchProvider; label: string }[] = [
  { value: "tavily", label: "Tavily" },
  { value: "brave", label: "Brave Search" },
  { value: "serpapi", label: "SerpAPI" },
  { value: "google", label: "Google Programmable Search" },
  { value: "searxng", label: "SearXNG (self-hosted)" },
];

export const READER_SERVICES: { value: ReaderService; label: string }[] = [
  { value: "jina", label: "Jina Reader" },
  { value: "firecrawl", label: "Firecrawl" },
];

export const MAX_DOMAINS = 200;
export const SAVED_KEY = "Saved. Enter a new key to replace it";

const LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

/** One line of a domain list as the API stores it, or null when it is not a bare host name. */
export function cleanDomain(line: string): string | null {
  const d = line.trim().toLowerCase().replace(/\.$/, "");
  if (!d || d.length > 253 || !d.includes(".")) return null;
  return d.split(".").every((l) => LABEL.test(l)) ? d : null;
}

/** A domain textarea as a list: blank lines dropped, each once; null when a line is not a domain. */
export function domainList(text: string): string[] | null {
  const out: string[] = [];
  for (const line of text.split("\n")) {
    if (!line.trim()) continue;
    const d = cleanDomain(line);
    if (!d) return null;
    if (!out.includes(d)) out.push(d);
  }
  return out;
}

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

export interface WebSearchDraft {
  enabled: boolean;
  provider: SearchProvider;
  /** A new key; blank keeps the stored one. */
  apiKey: string;
  engineId: string;
  url: string;
  results: string;
  safe: boolean;
  blocked: string;
  /** The provider the stored key belongs to, or null: a key is its service's. */
  keyFor: SearchProvider | null;
  keyMask: string | null;
}

export interface WebFetchDraft {
  enabled: boolean;
  mode: FetchMode;
  reader: ReaderService;
  apiKey: string;
  timeout: string;
  maxMb: string;
  robots: boolean;
  allowed: string;
  keyFor: ReaderService | null;
  keyMask: string | null;
}

export interface SettingsDraft {
  chat: JobDraft & { temperature: string; maxTokens: string; multimodal: boolean };
  icap: JobDraft & { prompt: string };
  essay: JobDraft & { prompt: string };
  web: { search: WebSearchDraft; fetch: WebFetchDraft };
}

export function draftFrom(s: AdminSettings): SettingsDraft {
  const job = (j: { connection_id: string | null; model: string | null }) => ({
    connectionId: j.connection_id ?? "",
    model: j.model ?? "",
  });
  const ws = s.web.search;
  const wf = s.web.fetch;
  return {
    chat: { ...job(s.chat), temperature: String(s.chat.temperature), maxTokens: String(s.chat.max_tokens), multimodal: s.chat.multimodal },
    icap: { ...job(s.icap), prompt: s.icap.prompt },
    essay: { ...job(s.essay), prompt: s.essay.prompt },
    web: {
      search: {
        enabled: ws.enabled, provider: ws.provider, apiKey: "", engineId: ws.engine_id ?? "", url: ws.url ?? "",
        results: String(ws.results), safe: ws.safe_search, blocked: ws.blocked_domains.join("\n"),
        keyFor: ws.key_mask ? ws.provider : null, keyMask: ws.key_mask,
      },
      fetch: {
        enabled: wf.enabled, mode: wf.mode, reader: wf.reader, apiKey: "", timeout: String(wf.timeout),
        maxMb: String(wf.max_page_mb), robots: wf.respect_robots, allowed: wf.allowed_domains.join("\n"),
        keyFor: wf.key_mask ? wf.reader : null, keyMask: wf.key_mask,
      },
    },
  };
}

function sameDomains(a: string, b: string) {
  return JSON.stringify(domainList(a) ?? a) === JSON.stringify(domainList(b) ?? b);
}

function searchChanged(a: WebSearchDraft, b: WebSearchDraft) {
  return a.enabled !== b.enabled || a.provider !== b.provider || a.apiKey.trim() !== "" ||
    a.engineId.trim() !== b.engineId.trim() || a.url.trim() !== b.url.trim() || Number(a.results) !== Number(b.results) ||
    a.safe !== b.safe || !sameDomains(a.blocked, b.blocked);
}

function fetchChanged(a: WebFetchDraft, b: WebFetchDraft) {
  return a.enabled !== b.enabled || a.mode !== b.mode || a.reader !== b.reader || a.apiKey.trim() !== "" ||
    Number(a.timeout) !== Number(b.timeout) || Number(a.maxMb) !== Number(b.maxMb) || a.robots !== b.robots ||
    !sameDomains(a.allowed, b.allowed);
}

function sameJob(a: JobDraft, b: JobDraft) {
  return a.connectionId === b.connectionId && a.model.trim() === b.model.trim();
}

/** Which sections differ from what is saved. */
export function changedSections(draft: SettingsDraft, saved: SettingsDraft) {
  return {
    chat:
      !sameJob(draft.chat, saved.chat) ||
      Number(draft.chat.temperature) !== Number(saved.chat.temperature) ||
      Number(draft.chat.maxTokens) !== Number(saved.chat.maxTokens) ||
      draft.chat.multimodal !== saved.chat.multimodal,
    icap: !sameJob(draft.icap, saved.icap) || draft.icap.prompt !== saved.icap.prompt,
    essay: !sameJob(draft.essay, saved.essay) || draft.essay.prompt !== saved.essay.prompt,
    search: searchChanged(draft.web.search, saved.web.search),
    fetch: fetchChanged(draft.web.fetch, saved.web.fetch),
  };
}

export function isDirty(draft: SettingsDraft, saved: SettingsDraft): boolean {
  return Object.values(changedSections(draft, saved)).some(Boolean);
}

export type WebErrorKey =
  | "web.search.key" | "web.search.url" | "web.search.engineId" | "web.search.results" | "web.search.blocked"
  | "web.fetch.key" | "web.fetch.timeout" | "web.fetch.maxMb" | "web.fetch.allowed";

export type DraftErrors = Partial<
  Record<
    "chat.connection" | "chat.model" | "chat.temperature" | "chat.maxTokens" | `${"icap" | "essay"}.${"connection" | "model" | "prompt"}` | WebErrorKey,
    string
  >
>;

/** Whether the draft has a key to use: a new one, or the stored one of the same service. */
export function hasSearchKey(d: WebSearchDraft): boolean {
  return d.apiKey.trim() !== "" || (d.keyFor !== null && d.keyFor === d.provider);
}

export function hasReaderKey(d: WebFetchDraft): boolean {
  return d.apiKey.trim() !== "" || (d.keyFor !== null && d.keyFor === d.reader);
}

function whole(v: string): number {
  return v.trim() === "" ? NaN : Number(v);
}

function domainErrors(text: string): string | undefined {
  const list = domainList(text);
  if (!list) return MSG.webDomain;
  if (list.length > MAX_DOMAINS) return MSG.webDomains;
  return undefined;
}

/** P-6 and P-7's rules, mirroring the API's draftSearch and draftFetch. */
export function webErrors(w: SettingsDraft["web"]): DraftErrors {
  const e: DraftErrors = {};
  const s = w.search;
  const n = whole(s.results);
  if (!Number.isInteger(n) || n < 1 || n > 10) e["web.search.results"] = MSG.webResults;
  const blocked = domainErrors(s.blocked);
  if (blocked) e["web.search.blocked"] = blocked;
  if (s.enabled && s.provider === "searxng") {
    if (!s.url.trim()) e["web.search.url"] = MSG.webURL;
    else if (!/^https?:\/\/[^/\s@?]+/i.test(s.url.trim())) e["web.search.url"] = MSG.webURLFull;
  }
  if (s.enabled && s.provider !== "searxng" && !hasSearchKey(s)) e["web.search.key"] = MSG.key;
  if (s.enabled && s.provider === "google" && !s.engineId.trim()) e["web.search.engineId"] = MSG.webEngineID;
  const f = w.fetch;
  const t = whole(f.timeout);
  if (!Number.isInteger(t) || t < 1 || t > 30) e["web.fetch.timeout"] = MSG.webTimeout;
  const mb = whole(f.maxMb);
  if (!Number.isInteger(mb) || mb < 1 || mb > 5) e["web.fetch.maxMb"] = MSG.webMaxMB;
  const allowed = domainErrors(f.allowed);
  if (allowed) e["web.fetch.allowed"] = allowed;
  if (f.enabled && f.mode === "reader" && !hasReaderKey(f)) e["web.fetch.key"] = MSG.webReaderKey;
  return e;
}

export function searchSave(s: WebSearchDraft): WebSearchSave {
  return {
    enabled: s.enabled, provider: s.provider, api_key: s.apiKey.trim() || null, engine_id: s.engineId.trim() || null,
    url: s.url.trim() || null, results: Number(s.results), safe_search: s.safe, blocked_domains: domainList(s.blocked) ?? [],
  };
}

export function fetchSave(f: WebFetchDraft): WebFetchSave {
  return {
    enabled: f.enabled, mode: f.mode, reader: f.reader, api_key: f.apiKey.trim() || null, timeout: Number(f.timeout),
    max_page_mb: Number(f.maxMb), respect_robots: f.robots, allowed_domains: domainList(f.allowed) ?? [],
  };
}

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
  return { ...e, ...webErrors(d.web) };
}

/** The Save changes body: only the sections that changed. */
export function saveBody(draft: SettingsDraft, saved: SettingsDraft): AdminSettingsSave {
  const changed = changedSections(draft, saved);
  const job = (j: JobDraft) => ({ connection_id: j.connectionId || null, model: j.model.trim() || null });
  const body: AdminSettingsSave = {};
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
  if (changed.search || changed.fetch) {
    body.web = {};
    if (changed.search) body.web.search = searchSave(draft.web.search);
    if (changed.fetch) body.web.fetch = fetchSave(draft.web.fetch);
  }
  return body;
}

/** Which tab a draft error is on, so Save changes can show it. */
export function errorTab(errors: DraftErrors): "ai" | "web" | null {
  const keys = Object.keys(errors);
  if (keys.length === 0) return null;
  return keys.some((k) => !k.startsWith("web.")) ? "ai" : "web";
}

/** "1,234 characters" */
export function characters(text: string): string {
  const n = [...text].length;
  return `${n.toLocaleString("en-US")} ${n === 1 ? "character" : "characters"}`;
}

/** PRD flow 9 (WP-17): only a connection that passed its test serves models. */
export const ONLY_TESTED_HINT = "Only a connection that passed its test can serve models. Test it in the table above.";
export const NOT_PASSED_WARNING = "This connection has not passed its last test.";

/** A job picker's option: a connection that is not Connected is shown with
 *  its status and cannot be chosen. */
export function connectionOption(c: Pick<AIConnection, "name" | "status">): { label: string; disabled: boolean } {
  if (c.status === "connected") return { label: c.name, disabled: false };
  return { label: `${c.name} (${STATUS[c.status].label})`, disabled: true };
}
