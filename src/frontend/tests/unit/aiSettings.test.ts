import { describe, expect, it } from "bun:test";

import {
  changedSections,
  characters,
  connectionErrors,
  connectionForm,
  connectionRequest,
  draftErrors,
  draftFrom,
  inUseMessage,
  isDirty,
  MSG,
  saveBody,
  type ConnectionForm,
  type SettingsDraft,
} from "@/lib/aiSettings";
import type { AdminSettings, AIConnection } from "@/types/aiSettings.types";

const SAVED: AdminSettings = {
  general: { require_literacy_test: true, gate_active: true, reason: null },
  chat: { connection_id: "c-1", model: "gpt-4o-mini", temperature: 1, max_tokens: 1024, multimodal: true },
  icap: { connection_id: "c-1", model: "gpt-4o-mini", prompt: "icap v2", version: 2, default_prompt: "icap default" },
  essay: { connection_id: null, model: null, prompt: "essay default", version: 0, default_prompt: "essay default" },
};

const CONN: AIConnection = {
  id: "c-1", name: "OpenAI", type: "openai", base_url: "https://api.openai.com/v1", key_mask: "sk-…a91f",
  status: "connected", status_message: "Responded in 420 ms", tested_at: null, used_by: [],
};

const form = (patch: Partial<ConnectionForm>): ConnectionForm => ({ type: "openai", name: "Main", apiKey: "sk-1", baseUrl: "", ...patch });

// PRD p.31, the add or edit modal.
describe("connectionErrors", () => {
  const cases: { name: string; f: ConnectionForm; others?: string[]; stored?: boolean; want: Record<string, string> }[] = [
    { name: "valid", f: form({}), want: {} },
    { name: "name required", f: form({ name: "  " }), want: { name: MSG.name } },
    { name: "name up to 60", f: form({ name: "n".repeat(61) }), want: { name: MSG.nameLen } },
    { name: "name unique ignoring case", f: form({ name: "openai " }), others: ["OpenAI"], want: { name: MSG.nameTaken } },
    { name: "key required on create", f: form({ apiKey: "" }), want: { apiKey: MSG.key } },
    { name: "blank key keeps the stored one", f: form({ apiKey: "" }), stored: true, want: {} },
    { name: "compatible needs no key but a base URL", f: form({ type: "compatible", apiKey: "" }), want: { baseUrl: MSG.base } },
    { name: "compatible with an address", f: form({ type: "compatible", apiKey: "", baseUrl: "http://vllm.internal:8000/v1" }), want: {} },
    { name: "address needs a scheme", f: form({ baseUrl: "api.example.com/v1" }), want: { baseUrl: MSG.baseURL } },
  ];
  for (const c of cases) {
    it(c.name, () => expect(connectionErrors(c.f, c.others ?? [], c.stored ?? false)).toEqual(c.want));
  }
});

describe("connection form and request", () => {
  const cases = [
    { name: "default address shows empty", got: connectionForm(CONN).baseUrl, want: "" },
    { name: "own address shows", got: connectionForm({ ...CONN, base_url: "https://proxy.example.com/v1" }).baseUrl, want: "https://proxy.example.com/v1" },
    { name: "key never prefilled", got: connectionForm(CONN).apiKey, want: "" },
    { name: "blank key sent as null", got: connectionRequest(form({ apiKey: " ", name: " Main " })), want: { type: "openai", name: "Main", api_key: null, base_url: null } },
    { name: "in use names the jobs", got: inUseMessage({ ...CONN, used_by: ["Chat model", "ICAP classifier"] }),
      want: "OpenAI is used by the Chat model and ICAP classifier. Choose another connection for that job and save first." },
    { name: "three jobs in a list", got: inUseMessage({ ...CONN, used_by: ["Chat model", "ICAP classifier", "Essay grader"] }),
      want: "OpenAI is used by the Chat model, ICAP classifier and Essay grader. Choose another connection for that job and save first." },
  ];
  for (const c of cases) it(c.name, () => expect(c.got).toEqual(c.want));
});

const edit = (f: (d: SettingsDraft) => void): SettingsDraft => {
  const d = structuredClone(draftFrom(SAVED));
  f(d);
  return d;
};

// P-4 and P-5's limits.
describe("draftErrors", () => {
  const cases: { name: string; d: SettingsDraft; want: Record<string, string> }[] = [
    { name: "saved values pass", d: draftFrom(SAVED), want: {} },
    { name: "temperature above 1", d: edit((d) => { d.chat.temperature = "1.2"; }), want: { "chat.temperature": MSG.temperature } },
    { name: "temperature empty", d: edit((d) => { d.chat.temperature = ""; }), want: { "chat.temperature": MSG.temperature } },
    { name: "temperature 0 is fine", d: edit((d) => { d.chat.temperature = "0"; }), want: {} },
    { name: "max tokens below 256", d: edit((d) => { d.chat.maxTokens = "255"; }), want: { "chat.maxTokens": MSG.maxTokens } },
    { name: "max tokens above 8192", d: edit((d) => { d.chat.maxTokens = "8193"; }), want: { "chat.maxTokens": MSG.maxTokens } },
    { name: "max tokens whole", d: edit((d) => { d.chat.maxTokens = "512.5"; }), want: { "chat.maxTokens": MSG.maxTokens } },
    { name: "connection without a model", d: edit((d) => { d.chat.model = " "; }), want: { "chat.model": MSG.model } },
    { name: "model without a connection", d: edit((d) => { d.essay.model = "m"; }), want: { "essay.connection": MSG.chooseConn } },
    { name: "empty prompt", d: edit((d) => { d.icap.prompt = "  "; }), want: { "icap.prompt": MSG.prompt } },
    { name: "prompt up to 20,000", d: edit((d) => { d.essay.prompt = "p".repeat(20_001); }), want: { "essay.prompt": MSG.promptLen } },
  ];
  for (const c of cases) it(c.name, () => expect(draftErrors(c.d)).toEqual(c.want));
});

// One Save changes sends only the sections that changed.
describe("saveBody", () => {
  const saved = draftFrom(SAVED);
  const cases: { name: string; d: SettingsDraft; dirty: boolean; want: object }[] = [
    { name: "nothing changed", d: saved, dirty: false, want: {} },
    { name: "same numbers typed differently", d: edit((d) => { d.chat.temperature = "1.0"; }), dirty: false, want: {} },
    { name: "literacy switch", d: edit((d) => { d.requireLiteracyTest = false; }), dirty: true, want: { general: { require_literacy_test: false } } },
    { name: "chat model", d: edit((d) => { d.chat.temperature = "0.4"; d.chat.model = " gpt-4o "; }), dirty: true,
      want: { chat: { connection_id: "c-1", model: "gpt-4o", temperature: 0.4, max_tokens: 1024, multimodal: true } } },
    { name: "prompt edit", d: edit((d) => { d.icap.prompt = "icap v3"; }), dirty: true,
      want: { icap: { connection_id: "c-1", model: "gpt-4o-mini", prompt: "icap v3" } } },
    { name: "cleared job sends nulls", d: edit((d) => { d.icap.connectionId = ""; d.icap.model = ""; }), dirty: true,
      want: { icap: { connection_id: null, model: null, prompt: "icap v2" } } },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(isDirty(c.d, saved)).toBe(c.dirty);
      expect(saveBody(c.d, saved)).toEqual(c.want);
    });
  }
  it("tells the sections apart", () => {
    expect(changedSections(edit((d) => { d.essay.prompt = "x"; }), saved)).toEqual({ general: false, chat: false, icap: false, essay: true });
  });
});

describe("characters", () => {
  const cases = [
    { name: "one", text: "a", want: "1 character" },
    { name: "thousands", text: "a".repeat(1234), want: "1,234 characters" },
    { name: "counts code points", text: "é😀", want: "2 characters" },
  ];
  for (const c of cases) it(c.name, () => expect(characters(c.text)).toBe(c.want));
});
