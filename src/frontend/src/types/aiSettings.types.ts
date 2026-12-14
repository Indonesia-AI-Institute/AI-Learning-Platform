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

/** GET and PUT /admin/settings: the whole Settings page. */
export interface AdminSettings {
  general: LiteracySettings;
  chat: ChatModelSettings;
  icap: PromptSettings;
  essay: PromptSettings;
}

/** A Save changes body: any section may be left out. */
export interface AdminSettingsSave {
  general?: { require_literacy_test: boolean };
  chat?: ChatModelSettings;
  icap?: { connection_id: string | null; model: string | null; prompt: string };
  essay?: { connection_id: string | null; model: string | null; prompt: string };
}
