import { describe, expect, it } from "bun:test";

import {
  changedSections,
  characters,
  cleanDomain,
  domainList,
  errorTab,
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
  web: {
    search: {
      enabled: true, provider: "tavily", key_mask: "tvl…1234", engine_id: null, url: null, results: 5, safe_search: true,
      blocked_domains: ["spam.com"],
    },
    fetch: {
      enabled: false, mode: "direct", reader: "jina", key_mask: null, timeout: 15, max_page_mb: 2, respect_robots: true,
      allowed_domains: [],
    },
  },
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
    { name: "same domains typed differently", d: edit((d) => { d.web.search.blocked = " Spam.com \n\n"; }), dirty: false, want: {} },
    { name: "web search", d: edit((d) => { d.web.search.results = "8"; d.web.search.apiKey = " tvly-new "; }), dirty: true,
      want: { web: { search: { enabled: true, provider: "tavily", api_key: "tvly-new", engine_id: null, url: null, results: 8,
        safe_search: true, blocked_domains: ["spam.com"] } } } },
    { name: "web fetch alone", d: edit((d) => { d.web.fetch.allowed = "wikipedia.org"; }), dirty: true,
      want: { web: { fetch: { enabled: false, mode: "direct", reader: "jina", api_key: null, timeout: 15, max_page_mb: 2,
        respect_robots: true, allowed_domains: ["wikipedia.org"] } } } },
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
    expect(changedSections(edit((d) => { d.essay.prompt = "x"; }), saved)).toEqual({ chat: false, icap: false, essay: true, search: false, fetch: false });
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

// P-6 and P-7 (D-035), mirroring the API's draftSearch and draftFetch.
describe("web draft errors", () => {
  const cases: { name: string; d: SettingsDraft; want: Record<string, string> }[] = [
    { name: "stored key of the same provider", d: edit(() => {}), want: {} },
    { name: "another provider needs its own key", d: edit((d) => { d.web.search.provider = "brave"; }), want: { "web.search.key": MSG.key } },
    { name: "a new key for it", d: edit((d) => { d.web.search.provider = "brave"; d.web.search.apiKey = "bk"; }), want: {} },
    { name: "no key needed while off", d: edit((d) => { d.web.search.provider = "brave"; d.web.search.enabled = false; }), want: {} },
    { name: "searxng needs its URL", d: edit((d) => { d.web.search.provider = "searxng"; }), want: { "web.search.url": MSG.webURL } },
    { name: "searxng URL must be one", d: edit((d) => { d.web.search.provider = "searxng"; d.web.search.url = "searx"; }), want: { "web.search.url": MSG.webURLFull } },
    { name: "google needs the engine ID", d: edit((d) => { d.web.search.provider = "google"; d.web.search.apiKey = "g"; }), want: { "web.search.engineId": MSG.webEngineID } },
    { name: "results 0", d: edit((d) => { d.web.search.results = "0"; }), want: { "web.search.results": MSG.webResults } },
    { name: "results not whole", d: edit((d) => { d.web.search.results = "2.5"; }), want: { "web.search.results": MSG.webResults } },
    { name: "a bad blocked domain", d: edit((d) => { d.web.search.blocked = "spam.com\nhttp://x.org"; }), want: { "web.search.blocked": MSG.webDomain } },
    { name: "201 domains", d: edit((d) => { d.web.fetch.allowed = Array.from({ length: 201 }, (_, i) => `d${i}.org`).join("\n"); }),
      want: { "web.fetch.allowed": MSG.webDomains } },
    { name: "timeout 0", d: edit((d) => { d.web.fetch.timeout = "0"; }), want: { "web.fetch.timeout": MSG.webTimeout } },
    { name: "page size 6", d: edit((d) => { d.web.fetch.maxMb = "6"; }), want: { "web.fetch.maxMb": MSG.webMaxMB } },
    { name: "reader needs its key", d: edit((d) => { d.web.fetch.enabled = true; d.web.fetch.mode = "reader"; }), want: { "web.fetch.key": MSG.webReaderKey } },
  ];
  for (const c of cases) it(c.name, () => expect(draftErrors(c.d)).toEqual(c.want));
});

describe("domains", () => {
  const clean = [
    { name: "trims and lowers", in: " Example.COM. ", want: "example.com" },
    { name: "punycode", in: "xn--bcher-kva.example", want: "xn--bcher-kva.example" },
    { name: "scheme", in: "https://example.com", want: null },
    { name: "path", in: "example.com/a", want: null },
    { name: "port", in: "example.com:80", want: null },
    { name: "single label", in: "localhost", want: null },
    { name: "leading dash", in: "-x.com", want: null },
  ];
  for (const c of clean) it(`cleanDomain ${c.name}`, () => expect(cleanDomain(c.in)).toBe(c.want));
  const lists = [
    { name: "blank lines and repeats", in: "a.org\n\n A.org\nb.org", want: ["a.org", "b.org"] },
    { name: "empty", in: "", want: [] },
    { name: "one bad line", in: "a.org\nnot a domain", want: null },
  ];
  for (const c of lists) it(`domainList ${c.name}`, () => expect(domainList(c.in)).toEqual(c.want));
});

describe("errorTab", () => {
  const cases = [
    { name: "none", e: {}, want: null },
    { name: "web only", e: { "web.search.key": "x" }, want: "web" },
    { name: "AI first", e: { "web.search.key": "x", "chat.model": "y" }, want: "ai" },
  ];
  for (const c of cases) it(c.name, () => expect(errorTab(c.e)).toBe(c.want as "ai" | "web" | null));
});
