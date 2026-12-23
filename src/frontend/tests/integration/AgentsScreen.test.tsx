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
// See AdminUsersScreen.test.tsx: the sidebar is stubbed, not what this is about.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { AgentsScreen } = await import("@/components/agents/AgentsScreen");

const API = "http://localhost:8000/api/v1";
const AGENTS_URL = `${API}/admin/agents`;
const TEST_ADMIN = { ...TEST_STUDENT, id: "admin-1", full_name: "Ada Admin", role: "admin" };

function agent(over: Record<string, unknown>) {
  return {
    id: "a-x", code: "AGT-0009", name: "Agent", description: null, persona: "p", approach: "", guardrails: "",
    response_style: "", web_search: false, web_fetch: false, owner_id: "admin-1", owner_name: "Ada Admin", owner_role: "admin", is_shared: true,
    is_default: false, tasks_count: 0, created_at: "", updated_at: "", ...over,
  };
}

const DEFAULT = agent({
  id: "a-1", code: "AGT-0001", name: "Default assistant", is_default: true, owner_id: null, owner_name: null,
  owner_role: null, tasks_count: 6, persona: "You are an expert AI tutor.",
});
const SOCRATIC = agent({
  id: "a-2", code: "AGT-0002", name: "Socratic tutor", description: "Asks guiding questions.", tasks_count: 2,
  guardrails: "Never give the final answer.",
});
const PRIVATE = agent({
  id: "a-3", code: "AGT-0003", name: "English buddy", is_shared: false, owner_id: "t-1",
  owner_name: "Hendra Wijaya", owner_role: "teacher",
});

function renderScreen(rows = [DEFAULT, SOCRATIC, PRIVATE]) {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
    http.get(AGENTS_URL, () => HttpResponse.json(rows)),
  );
  const Wrapper = withQueryClient();
  return render(<Wrapper><AgentsScreen scope="admin" /></Wrapper>);
}

describe("AgentsScreen, admin", () => {
  it("shows each agent's ID, badges, owner and task count", async () => {
    renderScreen();
    const card = await screen.findByRole("article", { name: "Socratic tutor" });
    expect(within(card).getByText("ID AGT-0002")).toBeInTheDocument();
    expect(within(card).getByText("Shared")).toBeInTheDocument();
    expect(card).toHaveTextContent("Ada Admin · Admin");
    expect(card).toHaveTextContent("2 tasks use this agent");
    expect(within(card).getByRole("button", { name: "Make default" })).toBeInTheDocument();

    const def = screen.getByRole("article", { name: "Default assistant" });
    expect(within(def).getByText("Default")).toBeInTheDocument();
    expect(def).toHaveTextContent("Platform · Built in");
    // The default can be neither made default again nor deleted.
    expect(within(def).queryByRole("button", { name: "Make default" })).toBeNull();
    expect(within(def).getByRole("button", { name: "Delete Default assistant" })).toBeDisabled();

    const priv = screen.getByRole("article", { name: "English buddy" });
    expect(within(priv).getByText("Private")).toBeInTheDocument();
    expect(within(priv).getByText("No task uses this agent")).toBeInTheDocument();
  });

  it("searches name, description and prompt on submit, and resets", async () => {
    const user = userEvent.setup();
    renderScreen();
    await screen.findByRole("article", { name: "Socratic tutor" });

    await user.type(screen.getByRole("searchbox", { name: "Search agents" }), "final answer");
    // Nothing filters until the search is run.
    expect(screen.getAllByRole("article")).toHaveLength(3);
    await user.keyboard("{Enter}");
    expect(screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"))).toEqual(["Socratic tutor"]);

    await user.clear(screen.getByRole("searchbox", { name: "Search agents" }));
    await user.type(screen.getByRole("searchbox", { name: "Search agents" }), "chemistry");
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(screen.getByText("No agents match")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Reset" }));
    expect(screen.getAllByRole("article")).toHaveLength(3);
  });

  it("deletes only once the agent's ID is typed", async () => {
    const user = userEvent.setup();
    let deleted: string | null = null;
    server.use(http.delete(`${AGENTS_URL}/:id`, ({ params }) => {
      deleted = params.id as string;
      return new HttpResponse(null, { status: 204 });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Delete English buddy" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/English buddy will be removed\. No task uses it\./)).toBeInTheDocument();
    const confirm = within(dialog).getByRole("button", { name: "Delete agent" });
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByLabelText(/to confirm/), "AGT-0002");
    expect(confirm).toBeDisabled();
    await user.clear(within(dialog).getByLabelText(/to confirm/));
    await user.type(within(dialog).getByLabelText(/to confirm/), "AGT-0003");
    await user.click(confirm);
    await waitFor(() => expect(deleted).toBe("a-3"));
  });

  // PRD p.8: an agent a task uses cannot be deleted (the API answers 409).
  it("keeps Delete off for an agent a task uses", async () => {
    const user = userEvent.setup();
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Delete Socratic tutor" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/Socratic tutor cannot be deleted yet\. 2 tasks use it/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/to confirm/), "AGT-0002");
    expect(within(dialog).getByRole("button", { name: "Delete agent" })).toBeDisabled();
  });

  it("warns that making a private agent the default shares it", async () => {
    const user = userEvent.setup();
    let made: string | null = null;
    server.use(http.post(`${AGENTS_URL}/:id/default`, ({ params }) => {
      made = params.id as string;
      return HttpResponse.json([]);
    }));
    renderScreen();
    const card = await screen.findByRole("article", { name: "English buddy" });
    await user.click(within(card).getByRole("button", { name: "Make default" }));

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("Make English buddy the default?")).toBeInTheDocument();
    expect(within(dialog).getByText(/Default assistant stops being the default but stays available/)).toBeInTheDocument();
    expect(within(dialog).getByText(/private to Hendra Wijaya/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Make default" }));
    await waitFor(() => expect(made).toBe("a-3"));
  });

  it("creates an agent, refusing it without a name or persona", async () => {
    const user = userEvent.setup();
    let posted: Record<string, unknown> | null = null;
    server.use(http.post(AGENTS_URL, async ({ request }) => {
      posted = (await request.json()) as Record<string, unknown>;
      return HttpResponse.json(agent({ id: "a-new" }), { status: 201 });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "New agent" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("New tutor agent")).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Create agent" }));
    // Blocked client-side; see the frontend CLAUDE.md on asserting outcome over FormMessage text.
    expect(posted).toBeNull();

    await user.type(within(dialog).getByLabelText("Agent name"), "Writing coach");
    await user.type(within(dialog).getByLabelText(/1\. Persona/), "You coach ");
    await user.click(within(dialog).getByRole("button", { name: "{student_name}" }));
    await user.click(within(dialog).getByRole("button", { name: "Create agent" }));
    await waitFor(() => expect(posted).not.toBeNull());
    expect(posted).toEqual({
      name: "Writing coach", description: null, persona: "You coach {student_name}",
      approach: "", guardrails: "", response_style: "", web_search: false, web_fetch: false,
    });
  });

  // WP-17: names are unique per scope; the 409 goes under Agent name.
  it("shows a taken name under Agent name", async () => {
    const user = userEvent.setup();
    server.use(http.post(AGENTS_URL, () => HttpResponse.json({ detail: "An agent with this name already exists." }, { status: 409 })));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "New agent" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Agent name"), "Socratic tutor");
    await user.type(within(dialog).getByLabelText(/1\. Persona/), "You ask.");
    await user.click(within(dialog).getByRole("button", { name: "Create agent" }));
    const name = within(dialog).getByLabelText("Agent name");
    await waitFor(() => expect(name).toHaveAttribute("aria-invalid", "true"));
    expect(dialog).toHaveTextContent("An agent with this name already exists.");
    expect(within(dialog).queryByRole("alert")).toBeNull();
  });

  it("previews the assembled prompt and opens View read-only", async () => {
    const user = userEvent.setup();
    renderScreen();
    const card = await screen.findByRole("article", { name: "Socratic tutor" });
    await user.click(within(card).getByRole("button", { name: "View" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("View tutor agent")).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: /Save|Create/ })).toBeNull();
    expect(within(dialog).getByLabelText("Agent name")).toHaveAttribute("readonly");

    await user.click(within(dialog).getByRole("button", { name: "Preview the full prompt the tutor receives" }));
    const preview = within(dialog).getByTestId("agent-prompt-preview").textContent ?? "";
    expect(preview).toContain('the class "{class_name}" on the task "{task_title}"');
    expect(preview).toContain("## Guardrails\nNever give the final answer.");
    expect(preview).not.toContain("## Teaching approach");
  });
});
