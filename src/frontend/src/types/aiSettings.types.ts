import type { LiteracySettings } from "@/types/admin.types";

/** The five connection types (PRD P-2). */
export type ConnectionType = "openai" | "gemini" | "claude" | "openrouter" | "compatible";

export type ConnectionStatus = "connected" | "unreachable" | "not_tested";

/** A row of the connections table (P-1). The key is never sent back. */
export interface AIConnection {
  id: string;
  name: string;
  type: ConnectionType;
  base_url: string;
  /** "sk-…a91f"; null for an OpenAI-compatible endpoint without auth. */
  key_mask: string | null;
  status: ConnectionStatus;
  /** "Responded in 420 ms", "Could not reach api.example.com." ... */
  status_message: string | null;
  tested_at: string | null;
  /** The jobs that use it: "Chat model", "ICAP classifier", "Essay grader". */
  used_by: string[];
}

/** The add or edit modal. A blank api_key on edit keeps the stored key. */
export interface ConnectionRequest {
  type: ConnectionType;
  name: string;
  api_key: string | null;
  base_url: string | null;
}

export interface ChatModelSettings {
  connection_id: string | null;
  model: string | null;
  temperature: number;
  max_tokens: number;
  multimodal: boolean;
}

export interface PromptSettings {
  connection_id: string | null;
  model: string | null;
  prompt: string;
  /** 0 until the first save of the default. */
  version: number;
  default_prompt: string;
}

/** The five search providers (PRD P-6). */
export type SearchProvider = "tavily" | "brave" | "serpapi" | "google" | "searxng";
export type FetchMode = "direct" | "reader";
export type ReaderService = "jina" | "firecrawl";

/** Web search, as saved (P-6, D-035). The key only as its mask. */
export interface WebSearchSettings {
  enabled: boolean;
  provider: SearchProvider;
  key_mask: string | null;
  /** Google Programmable Search's engine ID (cx). */
  engine_id: string | null;
  /** The SearXNG instance. */
  url: string | null;
  results: number;
  safe_search: boolean;
  blocked_domains: string[];
}

/** Web fetch, as saved (P-7, D-035). */
export interface WebFetchSettings {
  enabled: boolean;
  mode: FetchMode;
  reader: ReaderService;
  key_mask: string | null;
  timeout: number;
  max_page_mb: number;
  respect_robots: boolean;
  allowed_domains: string[];
}

/** GET and PUT /admin/settings: the whole Settings page. */
export interface AdminSettings {
  /** P-0, saved on the admin Literacy test page now (D-035). */
  general: LiteracySettings;
  chat: ChatModelSettings;
  icap: PromptSettings;
  essay: PromptSettings;
  web: { search: WebSearchSettings; fetch: WebFetchSettings };
}

/** The web sections of a save: a blank api_key keeps the stored key. */
export type WebSearchSave = Omit<WebSearchSettings, "key_mask"> & { api_key: string | null };
export type WebFetchSave = Omit<WebFetchSettings, "key_mask"> & { api_key: string | null };

/** A Save changes body: any section may be left out. */
export interface AdminSettingsSave {
  chat?: ChatModelSettings;
  icap?: { connection_id: string | null; model: string | null; prompt: string };
  essay?: { connection_id: string | null; model: string | null; prompt: string };
  web?: { search?: WebSearchSave; fetch?: WebFetchSave };
}

/** Test search or Test fetch: the line under the button. */
export interface WebTestResult {
  ok: boolean;
  message: string;
  count: number;
  bytes: number;
  ms: number;
}
