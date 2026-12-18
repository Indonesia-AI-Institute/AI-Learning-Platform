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
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { AgentsScreen } = await import("@/components/agents/AgentsScreen");
const { AgentPicker } = await import("@/components/tasks/AgentPicker");

const API = "http://localhost:8000/api/v1";
const TEACHER = { ...TEST_STUDENT, id: "t-1", full_name: "Hendra Wijaya", role: "teacher" };

function agent(over: Record<string, unknown>) {
  return {
    id: "a-x", code: "AGT-0009", name: "Agent", description: null, persona: "p", approach: "", guardrails: "",
    response_style: "", web_search: false, web_fetch: false, owner_id: "admin-1", owner_name: "Ada Admin", owner_role: "admin", is_shared: true,
    is_default: false, tasks_count: 0, created_at: "", updated_at: "", ...over,
  };
}

const DEFAULT = agent({ id: "a-1", code: "AGT-0001", name: "Default assistant", is_default: true, tasks_count: 6 });
const SOCRATIC = agent({ id: "a-2", code: "AGT-0002", name: "Socratic tutor", tasks_count: 4, guardrails: "Never give answers." });
const MINE = agent({
  id: "a-3", code: "AGT-0003", name: "English buddy", is_shared: false, owner_id: "t-1",
  owner_name: "Hendra Wijaya", owner_role: "teacher", tasks_count: 1,
});

function renderScreen(rows = [DEFAULT, SOCRATIC, MINE]) {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEACHER)),
    http.get(`${API}/agents`, () => HttpResponse.json(rows)),
  );
  const Wrapper = withQueryClient();
  return render(<Wrapper><AgentsScreen scope="teacher" /></Wrapper>);
}

// PRD T-15, D-025: Shared agents are view-and-duplicate; a teacher writes
// only their own Private ones, through /agents.
describe("AgentsScreen, teacher", () => {
  it("offers View and Duplicate on Shared agents, and writes only on their own", async () => {
    renderScreen();
    const shared = await screen.findByRole("article", { name: "Socratic tutor" });
    expect(within(shared).getByText("Shared")).toBeInTheDocument();
    expect(within(shared).queryByRole("button", { name: /Edit|Delete|Make default/ })).toBeNull();
    expect(shared).not.toHaveTextContent(/tasks? use/);
    expect(within(shared).getByRole("button", { name: "View" })).toBeInTheDocument();
    expect(within(shared).getByRole("button", { name: "Duplicate" })).toBeInTheDocument();

    const mine = screen.getByRole("article", { name: "English buddy" });
    expect(within(mine).getByText("Private")).toBeInTheDocument();
    expect(within(mine).getByRole("button", { name: "Edit English buddy" })).toBeInTheDocument();
    expect(within(mine).getByRole("button", { name: "Delete English buddy" })).toBeInTheDocument();
    expect(within(mine).queryByRole("button", { name: "Make default" })).toBeNull();
    expect(mine).toHaveTextContent("1 task uses this agent");
  });

  it("says so when the teacher has no private agents", async () => {
    renderScreen([DEFAULT, SOCRATIC]);
    expect(await screen.findByText(/You have no private agents yet/)).toBeInTheDocument();
  });

  it("creates a Private agent through /agents", async () => {
    const user = userEvent.setup();
    let posted: Record<string, unknown> | null = null;
    server.use(http.post(`${API}/agents`, async ({ request }) => {
      posted = (await request.json()) as Record<string, unknown>;
      return HttpResponse.json(agent({ id: "a-new", is_shared: false }), { status: 201 });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "New agent" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/Agents you create are private/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("Agent name"), "Lab helper");
    await user.type(within(dialog).getByLabelText(/1\. Persona/), "You help.");
    await user.click(within(dialog).getByRole("button", { name: "Create agent" }));
    await waitFor(() => expect(posted).not.toBeNull());
    expect(posted).toMatchObject({ name: "Lab helper", persona: "You help." });
  });

  it("duplicates a Shared agent into a Private copy", async () => {
    const user = userEvent.setup();
    let duplicated: string | null = null;
    server.use(http.post(`${API}/agents/:id/duplicate`, ({ params }) => {
      duplicated = params.id as string;
      return HttpResponse.json(agent({ id: "a-copy", is_shared: false }), { status: 201 });
    }));
    renderScreen();
    const shared = await screen.findByRole("article", { name: "Socratic tutor" });
    await user.click(within(shared).getByRole("button", { name: "Duplicate" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(/Socratic tutor \(copy\).*It will be private: only you can edit and use it\./)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Create copy" }));
    await waitFor(() => expect(duplicated).toBe("a-2"));
  });

  it("opens a Shared agent read-only with the Duplicate hint", async () => {
    const user = userEvent.setup();
    renderScreen();
    const shared = await screen.findByRole("article", { name: "Socratic tutor" });
    await user.click(within(shared).getByRole("button", { name: "View" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("Agent name")).toHaveAttribute("readonly");
    expect(within(dialog).getByText(/shared by an admin\. You can use it but not edit it/)).toBeInTheDocument();
  });

  it("edits their own agent through PUT /agents/:id", async () => {
    const user = userEvent.setup();
    let put: string | null = null;
    server.use(http.put(`${API}/agents/:id`, ({ params }) => {
      put = params.id as string;
      return HttpResponse.json(MINE);
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Edit English buddy" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(put).toBe("a-3"));
  });
});

describe("AgentPicker tags", () => {
  it("tags agents Shared or Private and links a teacher to /agents", async () => {
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json(TEACHER)),
      http.get(`${API}/agents`, () => HttpResponse.json([DEFAULT, MINE])),
    );
    const Wrapper = withQueryClient();
    render(<Wrapper><AgentPicker value={null} onChange={() => {}} /></Wrapper>);
    const def = await screen.findByRole("radio", { name: /Default assistant \(default\)/ });
    expect(within(def).getByText("Shared")).toBeInTheDocument();
    expect(within(screen.getByRole("radio", { name: /English buddy/ })).getByText("Private")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Manage tutor agents" })).toHaveAttribute("href", "/agents");
  });
});
