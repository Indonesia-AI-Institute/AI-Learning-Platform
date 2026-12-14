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
    ...patch,
  };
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
      saved = next;
      return HttpResponse.json(saved);
    }),
    http.get(`${API}/admin/ai-connections`, () => HttpResponse.json({ connections: conns })),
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

// P-0 and the shared save bar (PRD p.30-31).
describe("AdminSettingsScreen, General", () => {
  const notes = [
    { name: "on and holding", g: { require_literacy_test: true, gate_active: true, reason: null }, note: /On now/ },
    { name: "on but no questions", g: { require_literacy_test: true, gate_active: false, reason: "no_questions" }, note: /no questions/ },
    { name: "off", g: { require_literacy_test: false, gate_active: false, reason: "off" }, note: /^Off/ },
  ];
  for (const c of notes) {
    it(`explains the gate when ${c.name}`, async () => {
      renderSettings({ initial: settings({ general: c.g }) });
      expect(await screen.findByText(c.note)).toBeInTheDocument();
      expect(screen.getByRole("tab", { name: "General" })).toHaveAttribute("aria-selected", "true");
    });
  }

  it("saves only after Save changes, then says so", async () => {
    const { user, calls } = renderSettings();
    const sw = await screen.findByRole("switch", { name: "Require the literacy test" });
    expect(screen.getByRole("status")).toHaveTextContent("No unsaved changes.");
    await user.click(sw);
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
    expect(calls).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("All changes saved."));
    expect(calls).toEqual([{ method: "PUT", path: "/admin/settings", body: { general: { require_literacy_test: false } } }]);
    expect(screen.getByText(/^Off/)).toBeInTheDocument();
  });

  it("discards an unsaved change", async () => {
    const { user, calls } = renderSettings();
    const sw = await screen.findByRole("switch", { name: "Require the literacy test" });
    await user.click(sw);
    await user.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(sw).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("status")).toHaveTextContent("No unsaved changes.");
    expect(calls).toHaveLength(0);
  });

  it("asks before leaving with unsaved changes", async () => {
    const { user } = renderSettings();
    await user.click(await screen.findByRole("switch", { name: "Require the literacy test" }));
    await user.click(screen.getByRole("link", { name: "Users" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Leave without saving?" });
    await user.click(within(dialog).getByRole("button", { name: "Stay" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
  });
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
      const dialog = await screen.findByRole("dialog", { name: "Remove connection?" });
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
