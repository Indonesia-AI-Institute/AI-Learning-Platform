import { describe, it, expect, mock } from "bun:test";
import { useState } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

// CKEditor needs a real browser; a textarea stands in for it, with a file
// input that goes through the same upload function the editor's adapter
// calls.
mock.module("@/components/tasks/InstructionsEditor", () => ({
  default: function FakeEditor({ initialHtml, onChange, uploadImage, label }: {
    initialHtml: string; onChange: (h: string) => void; uploadImage: (f: File, html: string) => Promise<string>; label: string;
  }) {
    const [value, setValue] = useState(initialHtml);
    const set = (v: string) => { setValue(v); onChange(v); };
    return (
      <div>
        <textarea aria-label={label} value={value} onChange={(e) => set(e.target.value)} />
        <input
          type="file"
          aria-label="Upload image"
          onChange={async (e) => {
            const file = e.target.files?.[0];
            if (!file) return;
            try {
              const url = await uploadImage(file, value);
              set(`${value}<figure><img src="${url}"><figcaption>cap</figcaption></figure>`);
            } catch { /* the form shows the message */ }
          }}
        />
      </div>
    );
  },
}));

const { TaskEditorDialog } = await import("@/components/tasks/TaskEditorDialog");
const { RichText } = await import("@/components/tasks/RichText");

const API = "http://localhost:8000/api/v1";
const IMG = "11111111-2222-3333-4444-555555555555";
const agent = (over: Record<string, unknown>) => ({
  id: "a-x", code: "AGT-0009", name: "Agent", description: null, persona: "p", approach: "", guardrails: "",
  response_style: "", owner_id: null, owner_name: null, owner_role: null, is_shared: true, is_default: false,
  tasks_count: 0, created_at: "", updated_at: "", ...over,
});
const AGENTS = [
  agent({ id: "a-1", name: "Default assistant", is_default: true, description: "Clear, direct explanations." }),
  agent({ id: "a-2", name: "Socratic tutor", description: "Asks guiding questions." }),
];
const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0]);

function handlers({ agents = AGENTS } = {}) {
  const uploads: string[] = [];
  server.use(
    http.get(`${API}/agents`, () => HttpResponse.json(agents)),
    http.post(`${API}/classes/k-1/task-images`, () => {
      uploads.push(IMG);
      return HttpResponse.json({ id: IMG, url: `/task-images/${IMG}` }, { status: 201 });
    }),
    http.get(`${API}/task-images/${IMG}`, () => new HttpResponse(PNG, { headers: { "Content-Type": "image/png" } })),
  );
  return uploads;
}

type Task = Parameters<typeof TaskEditorDialog>[0]["task"];

function renderDialog(task?: Task) {
  const onSubmit = mock(async () => {});
  const onOpenChange = mock();
  const Wrapper = withQueryClient();
  render(
    <Wrapper>
      <TaskEditorDialog open onOpenChange={onOpenChange} classId="k-1" className="Physics 7A" task={task} onSubmit={onSubmit} />
    </Wrapper>,
  );
  return { onSubmit, onOpenChange };
}

describe("TaskEditorDialog (PRD T-8, TS-4)", () => {
  // T-8 (WP-17): the list is what the class's owner may attach, so an
  // admin editing a teacher's task gets the teacher's agents.
  it("asks for the agents of this class", async () => {
    const seen: (string | null)[] = [];
    handlers();
    server.use(http.get(`${API}/agents`, ({ request }) => {
      seen.push(new URL(request.url).searchParams.get("class_id"));
      return HttpResponse.json(AGENTS);
    }));
    renderDialog();
    expect(await screen.findByText("Socratic tutor")).toBeInTheDocument();
    expect(seen).toEqual(["k-1"]);
  });

  it("keeps Create task disabled until title, instructions and agent are filled", async () => {
    // No default agent, so none is picked for the user.
    handlers({ agents: [AGENTS[1]] });
    const user = userEvent.setup();
    renderDialog();
    const create = await screen.findByRole("button", { name: "Create task" });
    expect(create).toBeDisabled();
    await user.type(screen.getByLabelText("Title"), "Forces on a ramp");
    expect(create).toBeDisabled();
    await user.type(await screen.findByLabelText("Instructions for students"), "<p>Read</p>");
    expect(create).toBeDisabled();
    await user.click(await screen.findByRole("radio", { name: /Socratic tutor/ }));
    expect(create).toBeEnabled();
  });

  it("says when the title is missing", async () => {
    handlers();
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByLabelText("Title"));
    await user.tab();
    expect(screen.getByText("Enter a task title.")).toBeInTheDocument();
  });

  it("creates a task with the due date at 23:59 WIB and the default agent", async () => {
    handlers();
    const user = userEvent.setup();
    const { onSubmit, onOpenChange } = renderDialog();
    await user.type(screen.getByLabelText("Title"), "Forces on a ramp");
    await user.type(await screen.findByLabelText("Instructions for students"), "<p>Read the ramp.</p>");
    await user.type(screen.getByLabelText("Due date (optional)"), "2026-12-21");
    await waitFor(() => expect(screen.getByRole("radio", { name: /Default assistant/ })).toHaveAttribute("aria-checked", "true"));
    await user.click(screen.getByRole("button", { name: "Create task" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalledWith({
      title: "Forces on a ramp", description: "<p>Read the ramp.</p>", due_date: "2026-12-21T16:59:00.000Z", agent_id: "a-1",
    }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("uploads an image and saves its stored path, not the blob URL", async () => {
    const uploads = handlers();
    const user = userEvent.setup({ applyAccept: false });
    const { onSubmit } = renderDialog();
    await user.type(screen.getByLabelText("Title"), "Look at this");
    await user.type(await screen.findByLabelText("Instructions for students"), "<p>See:</p>");
    await user.upload(screen.getByLabelText("Upload image"), new File([PNG], "ramp.png", { type: "image/png" }));
    await waitFor(() => expect(uploads).toHaveLength(1));
    await waitFor(() => expect((screen.getByLabelText("Instructions for students") as HTMLTextAreaElement).value).toContain("blob:"));
    await user.click(screen.getByRole("button", { name: "Create task" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    const [values] = onSubmit.mock.calls[0] as unknown as [{ description: string }];
    expect(values.description).toContain(`<img src="/task-images/${IMG}">`);
    expect(values.description).not.toContain("blob:");
  });

  it("refuses a GIF before uploading it", async () => {
    const uploads = handlers();
    const user = userEvent.setup({ applyAccept: false });
    renderDialog();
    await user.upload(await screen.findByLabelText("Upload image"), new File(["GIF89a"], "a.gif", { type: "image/gif" }));
    expect(await screen.findByText("Images must be PNG, JPG or WebP.")).toBeInTheDocument();
    expect(uploads).toHaveLength(0);
  });

  it("edits a task: images show by blob URL and are saved back by path", async () => {
    handlers();
    const user = userEvent.setup();
    const { onSubmit } = renderDialog({
      title: "Ramp", description: `<p>Old</p><figure><img src="/task-images/${IMG}"></figure>`,
      due_date: "2026-12-21T16:59:00Z", agent_id: "a-2", agent_name: "Socratic tutor",
    });
    const editor = (await screen.findByLabelText("Instructions for students")) as HTMLTextAreaElement;
    expect(editor.value).toContain("blob:");
    expect(screen.getByLabelText("Due date (optional)")).toHaveValue("2026-12-21");
    await user.clear(screen.getByLabelText("Title"));
    await user.type(screen.getByLabelText("Title"), "Ramp, revised");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    const [values] = onSubmit.mock.calls[0] as unknown as [{ title: string; description: string; agent_id: string }];
    expect(values.title).toBe("Ramp, revised");
    expect(values.description).toBe(`<p>Old</p><figure><img src="/task-images/${IMG}"></figure>`);
    expect(values.agent_id).toBe("a-2");
  });

  it("shows plain text from before the editor as paragraphs", async () => {
    handlers();
    renderDialog({ title: "Old", description: "Line one\nline two", due_date: null, agent_id: "a-1" });
    expect(await screen.findByLabelText("Instructions for students")).toHaveValue("<p>Line one<br>line two</p>");
  });

  it("asks before throwing away changes", async () => {
    handlers();
    const user = userEvent.setup();
    const { onOpenChange } = renderDialog();
    // Picking the default agent for a new task is not a change.
    await waitFor(() => expect(screen.getByRole("radio", { name: /Default assistant/ })).toHaveAttribute("aria-checked", "true"));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    onOpenChange.mockClear();

    await user.type(screen.getByLabelText("Title"), "Half done");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(await screen.findByText("Discard changes?")).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Keep editing" }));
    expect(screen.getByLabelText("Title")).toHaveValue("Half done");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(await screen.findByRole("button", { name: "Discard" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("finds an agent by name or description", async () => {
    handlers();
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("radio", { name: /Socratic tutor/ });
    await user.type(screen.getByLabelText("Search agents"), "guiding");
    expect(screen.getByRole("radio", { name: /Socratic tutor/ })).toBeInTheDocument();
    expect(screen.queryByRole("radio", { name: /Default assistant/ })).toBeNull();
    await user.clear(screen.getByLabelText("Search agents"));
    await user.type(screen.getByLabelText("Search agents"), "zzz");
    expect(screen.getByText(/No agents match/)).toBeInTheDocument();
  });
});

describe("RichText (PRD S-10)", () => {
  function renderRich(html: string) {
    const Wrapper = withQueryClient();
    return render(<Wrapper><RichText html={html} /></Wrapper>);
  }

  it("renders the instructions with their images and captions", async () => {
    handlers();
    renderRich(
      `<h2>Ramp</h2><p>Read <strong>all</strong>.</p><ol><li>one</li></ol>` +
        `<p><a href="https://example.org/notes">notes</a></p><figure><img src="/task-images/${IMG}" alt="A ramp"><figcaption>30° ramp</figcaption></figure>`,
    );
    expect(screen.getByRole("heading", { level: 2, name: "Ramp" })).toBeInTheDocument();
    expect(screen.getByRole("listitem")).toHaveTextContent("one");
    const link = screen.getByRole("link", { name: "notes" });
    expect(link).toHaveAttribute("href", "https://example.org/notes");
    expect(link).toHaveAttribute("rel", "noreferrer noopener");
    expect(screen.getByText("30° ramp")).toBeInTheDocument();
    const img = await screen.findByRole("img", { name: "A ramp" });
    expect(img.getAttribute("src")).toStartWith("blob:");
  });

  it("never puts unsafe markup into the page", () => {
    const { container } = renderRich(
      `<p onclick="alert(1)">hi</p><script>alert(2)</script><img src="x" onerror="alert(3)">` +
        `<p><a href="javascript:alert(4)">bad</a></p><style>body{}</style>`,
    );
    const html = container.innerHTML;
    for (const bad of ["onclick", "<script", "onerror", "javascript:", "<style", "<img"]) expect(html).not.toContain(bad);
    expect(container).toHaveTextContent("hi");
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("says when an image cannot be loaded", async () => {
    server.use(http.get(`${API}/task-images/${IMG}`, () => HttpResponse.json({ detail: "Image not found." }, { status: 404 })));
    renderRich(`<figure><img src="/task-images/${IMG}"></figure>`);
    // The hook retries once before giving up.
    expect(await screen.findByText("Image could not be loaded", {}, { timeout: 4000 })).toBeInTheDocument();
  });
});
