import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));

// The sidebar calls usePathname, which the shared next/navigation mock
// does not have.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { AdminSettingsScreen } = await import("@/components/admin/AdminSettingsScreen");
const { default: Link } = await import("next/link");

const API = "http://localhost:8000/api/v1";
const TEST_ADMIN = { ...TEST_STUDENT, id: "admin-1", full_name: "Ada Admin", role: "admin" };

type Json = Record<string, unknown>;

const CONN = {
  id: "c-1", name: "OpenRouter", type: "openrouter", base_url: "https://openrouter.ai/api/v1", key_mask: "sk-…9f2d",
  status: "not_tested", status_message: null, tested_at: null, used_by: ["Chat model"],
};

function settings(patch: Json = {}): Json {
  return {
    general: { require_literacy_test: true, gate_active: true, reason: null },
    chat: { connection_id: "c-1", model: "vendor/free", temperature: 1, max_tokens: 1024, multimodal: true },
    icap: { connection_id: "c-1", model: "vendor/free", prompt: "icap v1", version: 1, default_prompt: "icap default" },
    essay: { connection_id: "c-1", model: "vendor/free", prompt: "essay v1", version: 1, default_prompt: "essay v1" },
    web: {
      search: {
        enabled: false, provider: "tavily", key_mask: null, engine_id: null, url: null, results: 5, safe_search: true,
        blocked_domains: [],
      },
      fetch: {
        enabled: false, mode: "direct", reader: "jina", key_mask: null, timeout: 15, max_page_mb: 2, respect_robots: true,
        allowed_domains: [],
      },
    },
    ...patch,
  };
}

function web(search: Json = {}, fetch: Json = {}): Json {
  const base = settings().web as { search: Json; fetch: Json };
  return { web: { search: { ...base.search, ...search }, fetch: { ...base.fetch, ...fetch } } };
}

function renderSettings({ initial = settings(), connections = [CONN] as Json[] } = {}) {
  const calls: { method: string; path: string; body?: unknown }[] = [];
  let conns = [...connections];
  let saved = initial;
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
    http.get(`${API}/admin/users/summary`, () => HttpResponse.json({ pending: 0 })),
    http.get(`${API}/admin/settings`, () => HttpResponse.json(saved)),
    http.put(`${API}/admin/settings`, async ({ request }) => {
      const body = (await request.json()) as Json;
      calls.push({ method: "PUT", path: "/admin/settings", body });
      const next: Json = { ...saved };
      if (body.general) {
        const on = (body.general as Json).require_literacy_test;
        next.general = { require_literacy_test: on, gate_active: false, reason: on ? "no_questions" : "off" };
      }
      if (body.chat) next.chat = body.chat;
      if (body.web) {
        const w = body.web as { search?: Json; fetch?: Json };
        const cur = saved.web as { search: Json; fetch: Json };
        const strip = (x: Json, mask: unknown) => {
          const { api_key, ...rest } = x;
          return { ...rest, key_mask: api_key ? "tvl…new1" : mask };
        };
        next.web = {
          search: w.search ? strip(w.search, cur.search.key_mask) : cur.search,
          fetch: w.fetch ? strip(w.fetch, cur.fetch.key_mask) : cur.fetch,
        };
      }
      saved = next;
      return HttpResponse.json(saved);
    }),
    http.get(`${API}/admin/ai-connections`, () => HttpResponse.json({ connections: conns })),
    http.post(`${API}/admin/settings/web/test-search`, async ({ request }) => {
      const body = (await request.json()) as Json;
      calls.push({ method: "POST", path: "/admin/settings/web/test-search", body });
      return HttpResponse.json({ ok: true, message: "5 results in 380 ms.", count: 5, bytes: 0, ms: 380 });
    }),
    http.post(`${API}/admin/settings/web/test-fetch`, async ({ request }) => {
      const body = (await request.json()) as Json;
      calls.push({ method: "POST", path: "/admin/settings/web/test-fetch", body });
      const blocked = String(body.url).includes("192.168.");
      return HttpResponse.json(blocked
        ? { ok: false, message: "Blocked: private network address.", count: 0, bytes: 0, ms: 3 }
        : { ok: true, message: "Fetched 38 KB in 520 ms.", count: 0, bytes: 38_000, ms: 520 });
    }),
    http.post(`${API}/admin/ai-connections`, async ({ request }) => {
      const body = (await request.json()) as Json;
      calls.push({ method: "POST", path: "/admin/ai-connections", body });
      if (body.name === "Taken") return HttpResponse.json({ detail: "A connection with this name already exists." }, { status: 422 });
      const created = { ...CONN, id: "c-2", name: body.name, type: body.type, key_mask: "sk-…1234", used_by: [] };
      conns = [...conns, created];
      return HttpResponse.json(created, { status: 201 });
    }),
    http.post(`${API}/admin/ai-connections/:id/test`, ({ params }) => {
      calls.push({ method: "POST", path: `/admin/ai-connections/${params.id}/test` });
      conns = conns.map((c) => (c.id === params.id ? { ...c, status: "connected", status_message: "Responded in 420 ms" } : c));
      return HttpResponse.json(conns.find((c) => c.id === params.id));
    }),
    http.delete(`${API}/admin/ai-connections/:id`, ({ params }) => {
      calls.push({ method: "DELETE", path: `/admin/ai-connections/${params.id}` });
      conns = conns.filter((c) => c.id !== params.id);
      return new HttpResponse(null, { status: 204 });
    })
  );
  const Wrapper = withQueryClient();
  render(
    <Wrapper>
      <Link href="/admin/users">Users</Link>
      <AdminSettingsScreen />
    </Wrapper>
  );
  return { user: userEvent.setup(), calls };
}

async function openAI(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("tab", { name: "AI providers" }));
  return screen.findByRole("region", { name: "Provider connections" });
}

async function openWeb(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("tab", { name: "Web search and fetch" }));
  return screen.findByRole("region", { name: "Web search" });
}

// Two tabs as the design, one save bar over both (PRD p.30-31, D-035).
describe("AdminSettingsScreen, tabs and the save bar", () => {
  it("shows AI providers first and Web search and fetch second, without General", async () => {
    renderSettings();
    const tabs = await screen.findAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual(["AI providers", "Web search and fetch"]);
    expect(tabs[0]).toHaveAttribute("aria-selected", "true");
    expect(screen.queryByRole("switch", { name: "Require the literacy test" })).not.toBeInTheDocument();
  });

  it("saves only after Save changes, then says so", async () => {
    const { user, calls } = renderSettings();
    await openWeb(user);
    expect(screen.getByRole("status")).toHaveTextContent("No unsaved changes.");
    await user.click(screen.getByRole("switch", { name: "Safe search" }));
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
    expect(calls).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("All changes saved."));
    expect(calls).toEqual([{
      method: "PUT", path: "/admin/settings", body: { web: { search: {
        enabled: false, provider: "tavily", api_key: null, engine_id: null, url: null, results: 5, safe_search: false,
        blocked_domains: [],
      } } },
    }]);
  });

  it("keeps one draft across both tabs and discards it", async () => {
    const { user, calls } = renderSettings();
    await openWeb(user);
    const safe = screen.getByRole("switch", { name: "Safe search" });
    await user.click(safe);
    await user.click(screen.getByRole("tab", { name: "AI providers" }));
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
    await user.click(screen.getByRole("button", { name: "Discard changes" }));
    await openWeb(user);
    expect(screen.getByRole("switch", { name: "Safe search" })).toHaveAttribute("aria-checked", "true");
    expect(calls).toHaveLength(0);
  });

  it("asks before leaving with unsaved changes", async () => {
    const { user } = renderSettings();
    await openWeb(user);
    await user.click(screen.getByRole("switch", { name: "Safe search" }));
    await user.click(screen.getByRole("link", { name: "Users" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Leave without saving?" });
    await user.click(within(dialog).getByRole("button", { name: "Stay" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
  });

  it("opens the tab with the error when Save changes finds one", async () => {
    const { user, calls } = renderSettings();
    await openWeb(user);
    await user.click(screen.getByRole("switch", { name: "Allow web search" }));
    await user.click(screen.getByRole("tab", { name: "AI providers" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(await screen.findByText("Enter the API key.")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Web search and fetch" })).toHaveAttribute("aria-selected", "true");
    expect(calls).toHaveLength(0);
  });
});

// P-6, P-7 (D-035): the fields show and hide as the design does.
describe("AdminSettingsScreen, Web search and fetch", () => {
  const fields = [
    { name: "tavily asks for a key", provider: "Tavily", shown: ["API key"], hidden: ["Instance URL", "Search engine ID"] },
    { name: "searxng asks for its instance", provider: "SearXNG (self-hosted)", shown: ["Instance URL"], hidden: ["API key", "Search engine ID"] },
    { name: "google asks for the engine ID too", provider: "Google Programmable Search", shown: ["API key", "Search engine ID"], hidden: ["Instance URL"] },
  ];
  for (const c of fields) {
    it(c.name, async () => {
      const { user } = renderSettings();
      const card = await openWeb(user);
      await user.selectOptions(within(card).getByLabelText("Search provider"), c.provider);
      for (const l of c.shown) expect(within(card).getByLabelText(l)).toBeInTheDocument();
      for (const l of c.hidden) expect(within(card).queryByLabelText(l)).not.toBeInTheDocument();
    });
  }

  it("shows the reader service and its key only for Reader service", async () => {
    const { user } = renderSettings();
    await openWeb(user);
    const card = screen.getByRole("region", { name: "Web fetch" });
    expect(within(card).queryByRole("combobox", { name: "Reader service" })).toBeNull();
    await user.click(within(card).getByRole("radio", { name: "Reader service" }));
    expect(within(card).getByRole("combobox", { name: "Reader service" })).toBeInTheDocument();
    expect(within(card).getByLabelText("Service API key")).toBeInTheDocument();
    expect(within(card).getByRole("switch", { name: "Block private network addresses" })).toBeDisabled();
  });

  it("shows a saved key only as its mask and keeps it when left blank", async () => {
    const { user, calls } = renderSettings({ initial: settings(web({ enabled: true, key_mask: "tvl…1234" })) });
    const card = await openWeb(user);
    const key = within(card).getByLabelText("API key");
    expect(key).toHaveValue("");
    expect(key).toHaveAttribute("placeholder", "Saved. Enter a new key to replace it");
    expect(within(card).getByText("Saved key tvl…1234")).toBeInTheDocument();
    await user.clear(within(card).getByLabelText("Results per search"));
    await user.type(within(card).getByLabelText("Results per search"), "8");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(((calls[0].body as Json).web as Json).search).toMatchObject({ api_key: null, results: 8 });
  });

  const invalid = [
    { name: "results out of range", label: "Results per search", value: "11", msg: "Results per search must be between 1 and 10." },
    { name: "timeout out of range", label: "Timeout", value: "31", msg: "Timeout must be between 1 and 30 seconds." },
    { name: "page size out of range", label: "Max page size", value: "6", msg: "Max page size must be between 1 and 5 MB." },
    { name: "a domain with a scheme", label: "Blocked domains", value: "https://spam.com", msg: "Enter one domain per line, such as example.com." },
  ];
  for (const c of invalid) {
    it(`refuses ${c.name}`, async () => {
      const { user, calls } = renderSettings();
      await openWeb(user);
      const input = screen.getByLabelText(c.label);
      await user.clear(input);
      await user.type(input, c.value);
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      expect(await screen.findByText(c.msg)).toBeInTheDocument();
      expect(calls).toHaveLength(0);
    });
  }

  it("saves domains one per line as a list", async () => {
    const { user, calls } = renderSettings();
    await openWeb(user);
    await user.type(screen.getByLabelText("Allowed domains"), "Wikipedia.org{enter}{enter}britannica.com");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(((calls[0].body as Json).web as Json).fetch).toMatchObject({ allowed_domains: ["wikipedia.org", "britannica.com"] });
  });

  const searchTests = [
    { name: "while off", initial: web(), sent: false, msg: "Turn on web search first." },
    { name: "searxng without its URL", initial: web({ enabled: true, provider: "searxng" }), sent: false, msg: "Enter the instance URL first." },
    { name: "with the draft", initial: web({ enabled: true, key_mask: "tvl…1234" }), sent: true, msg: "5 results in 380 ms." },
  ];
  for (const c of searchTests) {
    it(`Test search ${c.name}`, async () => {
      const { user, calls } = renderSettings({ initial: settings(c.initial) });
      const card = await openWeb(user);
      await user.click(within(card).getByRole("button", { name: "Test search" }));
      expect(await within(card).findByText(c.msg)).toBeInTheDocument();
      expect(calls.some((x) => x.path === "/admin/settings/web/test-search")).toBe(c.sent);
    });
  }

  const fetchTests = [
    { name: "while off", initial: web(), url: null, msg: "Turn on web fetch first." },
    { name: "without a full URL", initial: web({}, { enabled: true }), url: "wikipedia", msg: "Enter a full URL starting with https://." },
    { name: "refused by the server", initial: web({}, { enabled: true }), url: "http://192.168.1.5/", msg: "Blocked: private network address." },
    { name: "fetched", initial: web({}, { enabled: true }), url: null, msg: "Fetched 38 KB in 520 ms." },
  ];
  for (const c of fetchTests) {
    it(`Test fetch ${c.name}`, async () => {
      const { user } = renderSettings({ initial: settings(c.initial) });
      await openWeb(user);
      const card = screen.getByRole("region", { name: "Web fetch" });
      if (c.url !== null) {
        await user.clear(within(card).getByLabelText("Test URL"));
        await user.type(within(card).getByLabelText("Test URL"), c.url);
      }
      await user.click(within(card).getByRole("button", { name: "Test fetch" }));
      expect(await within(card).findByText(c.msg)).toBeInTheDocument();
    });
  }
});

// P-1..P-5 (D-027).
describe("AdminSettingsScreen, AI providers", () => {
  it("lists connections with the masked key, type and status", async () => {
    const { user } = renderSettings();
    const table = await openAI(user);
    const row = within(table).getByRole("row", { name: /OpenRouter/ });
    for (const text of ["sk-…9f2d", "https://openrouter.ai/api/v1", "Not tested"]) {
      expect(within(row).getByText(text, { exact: false })).toBeInTheDocument();
    }
  });

  it("says what to do with no connections", async () => {
    const { user } = renderSettings({ initial: settings({ chat: { connection_id: null, model: null, temperature: 1, max_tokens: 1024, multimodal: true } }), connections: [] });
    const section = await openAI(user);
    expect(within(section).getByText("No connections yet. Add one to choose models.")).toBeInTheDocument();
  });

  it("tests a connection and shows the result inline", async () => {
    const { user, calls } = renderSettings();
    const table = await openAI(user);
    await user.click(within(table).getByRole("button", { name: "Test OpenRouter" }));
    expect(await within(table).findByText("Responded in 420 ms")).toBeInTheDocument();
    expect(within(table).getByText("Connected")).toBeInTheDocument();
    expect(calls).toEqual([{ method: "POST", path: "/admin/ai-connections/c-1/test" }]);
  });

  const adds = [
    { name: "adds a connection", conn: "School OpenAI", key: "sk-new-1234", sent: true, shows: /School OpenAI/ },
    { name: "needs a key", conn: "No key", key: "", sent: false, shows: /Enter the API key\./ },
    { name: "shows the API's refusal", conn: "Taken", key: "sk-new-1234", sent: true, shows: /A connection with this name already exists\./ },
  ];
  for (const c of adds) {
    it(c.name, async () => {
      const { user, calls } = renderSettings();
      await openAI(user);
      await user.click(screen.getByRole("button", { name: "Add connection" }));
      const dialog = await screen.findByRole("dialog", { name: "Add connection" });
      await user.type(within(dialog).getByLabelText("Name"), c.conn);
      if (c.key) await user.type(within(dialog).getByLabelText("API key"), c.key);
      await user.click(within(dialog).getByRole("button", { name: "Add connection" }));
      expect((await screen.findAllByText(c.shows)).length).toBeGreaterThan(0);
      const posts = calls.filter((x) => x.method === "POST");
      expect(posts).toHaveLength(c.sent ? 1 : 0);
      if (c.sent) expect(posts[0].body).toEqual({ type: "openai", name: c.conn, api_key: c.key, base_url: null });
    });
  }

  const removals = [
    { name: "blocks removing a connection in use", usedBy: ["Chat model"], deleted: false },
    { name: "removes an unused connection after typing confirm", usedBy: [], deleted: true },
  ];
  for (const c of removals) {
    it(c.name, async () => {
      const { user, calls } = renderSettings({ connections: [{ ...CONN, used_by: c.usedBy }] });
      const table = await openAI(user);
      await user.click(within(table).getByRole("button", { name: "Remove OpenRouter" }));
      const dialog = await screen.findByRole("dialog", { name: "Remove this connection?" });
      if (!c.deleted) {
        expect(within(dialog).getByText("OpenRouter is used by the Chat model. Choose another connection for that job and save first.")).toBeInTheDocument();
        expect(within(dialog).queryByRole("button", { name: "Remove connection" })).not.toBeInTheDocument();
        return;
      }
      const confirm = within(dialog).getByRole("button", { name: "Remove connection" });
      expect(confirm).toBeDisabled();
      await user.type(within(dialog).getByLabelText(/to confirm/), "confirm");
      await user.click(confirm);
      await waitFor(() => expect(calls).toContainEqual({ method: "DELETE", path: "/admin/ai-connections/c-1" }));
    });
  }

  it("refuses a temperature out of range, then saves the Chat model", async () => {
    const { user, calls } = renderSettings();
    await openAI(user);
    const temp = screen.getByLabelText("Temperature");
    await user.clear(temp);
    await user.type(temp, "1.5");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(await screen.findByText("Temperature must be between 0 and 1.")).toBeInTheDocument();
    expect(calls).toHaveLength(0);
    await user.clear(temp);
    await user.type(temp, "0.4");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0].body).toEqual({ chat: { connection_id: "c-1", model: "vendor/free", temperature: 0.4, max_tokens: 1024, multimodal: true } });
  });

  it("resets a prompt to the default and counts its characters", async () => {
    const { user } = renderSettings();
    await openAI(user);
    const section = screen.getByRole("region", { name: "ICAP classifier system prompt" });
    expect(within(section).getByText("Version 1")).toBeInTheDocument();
    expect(within(section).getByText(/^7 characters\. Changes apply to chats classified after you save\./)).toBeInTheDocument();
    await user.click(within(section).getByRole("button", { name: "Reset to default" }));
    expect(within(section).getByLabelText("System prompt")).toHaveValue("icap default");
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
  });
});

// PRD flow 9 (D-043 Q-c): only a connection that passed its test serves models.
describe("AdminSettingsScreen job pickers (WP-17)", () => {
  const cases = [
    { name: "connected: choosable, the hint", status: "connected", label: "OpenRouter", disabled: false, warning: false },
    { name: "not tested: disabled, the warning", status: "not_tested", label: "OpenRouter (Not tested)", disabled: true, warning: true },
    { name: "unreachable: disabled, the warning", status: "unreachable", label: "OpenRouter (Unreachable)", disabled: true, warning: true },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      const { user } = renderSettings({ connections: [{ ...CONN, status: c.status }] });
      await openAI(user);
      const pickers = await screen.findAllByLabelText("Provider connection");
      expect(pickers.length).toBe(3);
      for (const picker of pickers) {
        const option = within(picker).getByRole("option", { name: c.label }) as HTMLOptionElement;
        expect(option.disabled).toBe(c.disabled);
      }
      const warnings = screen.queryAllByText("This connection has not passed its last test.");
      const hints = screen.queryAllByText("Only a connection that passed its test can serve models. Test it in the table above.");
      expect(warnings.length).toBe(c.warning ? 3 : 0);
      expect(hints.length).toBe(c.warning ? 0 : 3);
    });
  }
});

