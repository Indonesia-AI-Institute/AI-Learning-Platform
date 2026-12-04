import { describe, it, expect, mock } from "bun:test";
import { useState } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse, delay } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";
import { TutorAgentSelect } from "@/components/tasks/TutorAgentSelect";

const API = "http://localhost:8000/api/v1";
const agent = (over: Record<string, unknown>) => ({
  id: "a-x", code: "AGT-0009", name: "Agent", description: null, persona: "p", approach: "", guardrails: "",
  response_style: "", owner_id: null, owner_name: null, owner_role: null, is_shared: true, is_default: false,
  tasks_count: 0, created_at: "", updated_at: "", ...over,
});
const AGENTS = [
  agent({ id: "a-1", name: "Default assistant", is_default: true, description: "Clear, direct explanations." }),
  agent({ id: "a-2", name: "Socratic tutor", description: "Asks guiding questions." }),
];

function Harness({ initial, preselect = false, onChange = () => {} }: { initial: string | null; preselect?: boolean; onChange?: (id: string) => void }) {
  const [value, setValue] = useState<string | null>(initial);
  return <TutorAgentSelect value={value} preselectDefault={preselect} onChange={(id) => { setValue(id); onChange(id); }} />;
}

function renderSelect(props: Parameters<typeof Harness>[0]) {
  // Slow enough that the first render happens before the agents arrive,
  // as on the edit page with a cold cache. happy-dom does not reproduce
  // the Radix Select quirk this once hid the default in Chrome (see the
  // component), so these pin the behaviour; the browser check found it.
  server.use(http.get(`${API}/agents`, async () => { await delay(50); return HttpResponse.json(AGENTS); }));
  const Wrapper = withQueryClient();
  return render(<Wrapper><Harness {...props} /></Wrapper>);
}

describe("TutorAgentSelect", () => {
  it("shows the default a task follows when its agent_id is null", async () => {
    renderSelect({ initial: null });
    const trigger = await screen.findByRole("combobox", { name: "Tutor agent" });
    await waitFor(() => expect(trigger).toHaveTextContent("Default assistant (default)"));
    expect(screen.getByText("Clear, direct explanations.")).toBeInTheDocument();
  });

  it("shows a task's own agent", async () => {
    renderSelect({ initial: "a-2" });
    const trigger = await screen.findByRole("combobox", { name: "Tutor agent" });
    await waitFor(() => expect(trigger).toHaveTextContent("Socratic tutor"));
  });

  it("picks the default for a new task once the agents load", async () => {
    const picked = mock();
    renderSelect({ initial: null, preselect: true, onChange: picked });
    await waitFor(() => expect(picked).toHaveBeenCalledWith("a-1"));
  });
});
