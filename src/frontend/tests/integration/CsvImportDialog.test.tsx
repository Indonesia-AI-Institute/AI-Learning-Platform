import { describe, it, expect, mock, afterEach, spyOn } from "bun:test";
import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));

// Same reason as AdminUsersScreen.test.tsx: bun's module mocks are global
// to the whole run and the "next/navigation" namespace is built once, so a
// `usePathname` added here would not exist for the other files that mock it
// with useRouter alone. The last test in this file renders the whole
// AdminUsersScreen (to prove the header button is wired to this dialog),
// whose DashboardLayout renders a Sidebar that calls usePathname — so the
// sidebar is stubbed out exactly as that file does it.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { CsvImportDialog } = await import("@/components/admin/CsvImportDialog");
const { AdminUsersScreen } = await import("@/components/admin/AdminUsersScreen");

const API = "http://localhost:8000/api/v1";
const VALIDATE_URL = `${API}/admin/users/import/validate`;
const IMPORT_URL = `${API}/admin/users/import`;

const CSV = "full_name,email,id,role\nBudi Santoso,budi@example.com,2024-1,student\n";

// One row of the per-row verdicts both endpoints return. An empty
// `problem` is what makes a row importable.
function makeRow(overrides: Record<string, unknown> = {}) {
  return {
    line: 2,
    full_name: "Budi Santoso",
    email: "budi@example.com",
    id_number: "2024-1",
    role: "student",
    password_from_file: false,
    problem: "",
    ...overrides,
  };
}

// Mounts the dialog behind a button so closing and reopening it goes
// through the same `open` prop the real screen drives.
function Harness() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button onClick={() => setOpen(true)}>Open importer</button>
      <CsvImportDialog open={open} onOpenChange={setOpen} />
    </>
  );
}

function renderHarness() {
  const Wrapper = withQueryClient();
  const view = render(
    <Wrapper>
      <Harness />
    </Wrapper>
  );
  return { user: userEvent.setup(), view };
}

async function openDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Open importer" }));
  return screen.getByRole("button", { name: /check the file/i });
}

// Step 1 -> step 2: pick a file and ask the server to check it.
async function uploadAndCheck(
  user: ReturnType<typeof userEvent.setup>,
  csv = CSV
) {
  const file = new File([csv], "users.csv", { type: "text/csv" });
  await user.upload(screen.getByLabelText(/csv file/i), file);
  await user.click(screen.getByRole("button", { name: /check the file/i }));
}

afterEach(() => {
  mock.restore();
});

describe("CsvImportDialog steps", () => {
  it("advances upload -> preview -> done in order", async () => {
    server.use(
      http.post(VALIDATE_URL, () => HttpResponse.json({ rows: [makeRow()] })),
      http.post(IMPORT_URL, () =>
        HttpResponse.json({
          created: 1,
          skipped: 0,
          passwords: [{ email: "budi@example.com", temporary_password: "Kx7-aa-91" }],
          rows: [makeRow()],
        })
      )
    );

    const { user } = renderHarness();
    await openDialog(user);

    // Step 1: the requirements, and nothing from later steps.
    expect(screen.getByText(/full_name,email,id,role/)).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();

    await uploadAndCheck(user);

    // Step 2: the per-row verdicts.
    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(screen.getByText("budi@example.com")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /check the file/i })).toBeNull();

    await user.click(screen.getByRole("button", { name: /^import 1 user$/i }));

    // Step 3.
    expect(await screen.findByText(/1 account created/i)).toBeInTheDocument();
    expect(screen.getByText("Kx7-aa-91")).toBeInTheDocument();
  });

  it("sends the file's text as a JSON csv field, not a multipart upload", async () => {
    let body: unknown = null;
    server.use(
      http.post(VALIDATE_URL, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ rows: [makeRow()] });
      })
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(body).toEqual({ csv: CSV });
  });
});

describe("CsvImportDialog preview", () => {
  it("shows a row's problem text and marks the row apart from the good ones", async () => {
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json({
          rows: [
            makeRow({ line: 2, email: "ok@example.com" }),
            makeRow({
              line: 3,
              email: "taken@example.com",
              problem: "An account with this email already exists.",
            }),
          ],
        })
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    const problem = await screen.findByText("An account with this email already exists.");
    const badRow = problem.closest("tr");
    expect(badRow).not.toBeNull();
    expect(badRow).toHaveAttribute("data-problem", "true");

    const goodRow = screen.getByText("ok@example.com").closest("tr");
    expect(goodRow).not.toBeNull();
    expect(goodRow).not.toHaveAttribute("data-problem");
  });

  it("counts the ready and the broken rows", async () => {
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json({
          rows: [
            makeRow({ line: 2, email: "a@example.com" }),
            makeRow({ line: 3, email: "b@example.com" }),
            makeRow({ line: 4, email: "c@example.com", problem: "Role must be teacher or student." }),
          ],
        })
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    expect(await screen.findByText("2 ready, 1 needs a fix")).toBeInTheDocument();
  });

  it("counts only the importable rows on the primary button", async () => {
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json({
          rows: [
            makeRow({ line: 2, email: "a@example.com" }),
            makeRow({ line: 3, email: "b@example.com" }),
            makeRow({ line: 4, email: "c@example.com", problem: "Email is not valid." }),
          ],
        })
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    const confirm = await screen.findByRole("button", { name: /^import 2 users$/i });
    expect(confirm).toBeEnabled();
  });

  it("disables the import when no row is importable", async () => {
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json({
          rows: [
            makeRow({ line: 2, problem: "Email is not valid." }),
            makeRow({ line: 3, email: "b@example.com", problem: "Role must be teacher or student." }),
          ],
        })
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    expect(await screen.findByRole("button", { name: /^import 0 users$/i })).toBeDisabled();
  });
});

describe("CsvImportDialog whole-file rejections", () => {
  it("surfaces the server's 400 message verbatim", async () => {
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json(
          { detail: "The CSV must have the columns full_name, email, id, role. Missing: id." },
          { status: 400 }
        )
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);

    expect(
      await screen.findByText(
        "The CSV must have the columns full_name, email, id, role. Missing: id."
      )
    ).toBeInTheDocument();
    // Rejected whole-file: it stays on step 1 so the admin can pick another file.
    expect(screen.getByRole("button", { name: /check the file/i })).toBeInTheDocument();
  });

  it("surfaces a 400 from the import step verbatim too", async () => {
    server.use(
      http.post(VALIDATE_URL, () => HttpResponse.json({ rows: [makeRow()] })),
      http.post(IMPORT_URL, () =>
        HttpResponse.json(
          { detail: "A single import is limited to 500 rows. Split the file and import it in parts." },
          { status: 400 }
        )
      )
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);
    await user.click(await screen.findByRole("button", { name: /^import 1 user$/i }));

    expect(
      await screen.findByText(
        "A single import is limited to 500 rows. Split the file and import it in parts."
      )
    ).toBeInTheDocument();
  });
});

describe("CsvImportDialog done step", () => {
  const RESULT = {
    created: 2,
    skipped: 1,
    passwords: [
      { email: "a@example.com", temporary_password: "Aa1-bb-22" },
      { email: "b@example.com", temporary_password: "Cc3-dd-44" },
    ],
    rows: [
      makeRow({ line: 2, email: "a@example.com" }),
      makeRow({ line: 3, email: "b@example.com" }),
      makeRow({ line: 4, email: "c@example.com", problem: "An account with this email already exists." }),
    ],
  };

  function serveImport() {
    server.use(
      http.post(VALIDATE_URL, () => HttpResponse.json({ rows: RESULT.rows })),
      http.post(IMPORT_URL, () => HttpResponse.json(RESULT))
    );
  }

  async function runImport(user: ReturnType<typeof userEvent.setup>) {
    await openDialog(user);
    await uploadAndCheck(user);
    await user.click(await screen.findByRole("button", { name: /^import 2 users$/i }));
    return screen.findByRole("button", { name: /download passwords/i });
  }

  it("shows how many accounts were created and how many were skipped", async () => {
    serveImport();
    const { user } = renderHarness();
    await runImport(user);

    expect(screen.getByText("2 accounts created, 1 skipped.")).toBeInTheDocument();
  });

  it("builds the passwords CSV in the browser from the import response", async () => {
    serveImport();
    const createObjectURL = spyOn(URL, "createObjectURL").mockReturnValue("blob:passwords");

    const { user } = renderHarness();
    const download = await runImport(user);

    let posted = 0;
    server.use(
      http.post(`${IMPORT_URL}/passwords`, () => {
        posted += 1;
        return HttpResponse.json({});
      })
    );

    await user.click(download);

    expect(createObjectURL).toHaveBeenCalled();
    const blob = createObjectURL.mock.calls.at(-1)?.[0] as Blob;
    const text = await blob.text();
    expect(text).toContain("Aa1-bb-22");
    expect(text).toContain("Cc3-dd-44");
    expect(text).toContain("a@example.com");
    // Nothing was fetched to produce it: the passwords exist only in the
    // response already in hand.
    expect(posted).toBe(0);
  });

  it("offers the skipped rows as a CSV built the same way", async () => {
    serveImport();
    const createObjectURL = spyOn(URL, "createObjectURL").mockReturnValue("blob:skipped");

    const { user } = renderHarness();
    await runImport(user);
    await user.click(screen.getByRole("button", { name: /download the skipped rows/i }));

    const blob = createObjectURL.mock.calls.at(-1)?.[0] as Blob;
    const text = await blob.text();
    expect(text).toContain("c@example.com");
    expect(text).toContain("An account with this email already exists.");
    // The rows that were created are not something to re-import.
    expect(text).not.toContain("a@example.com");
  });

  it("revokes every object URL it handed out when it unmounts", async () => {
    serveImport();
    spyOn(URL, "createObjectURL").mockReturnValue("blob:passwords");
    const revoke = spyOn(URL, "revokeObjectURL");

    const { user, view } = renderHarness();
    const download = await runImport(user);
    await user.click(download);

    view.unmount();

    expect(revoke).toHaveBeenCalledWith("blob:passwords");
  });

  it("will not let Escape throw the only copy of the passwords away", async () => {
    serveImport();
    const { user } = renderHarness();
    await runImport(user);

    await user.keyboard("{Escape}");

    expect(screen.getByText("Aa1-bb-22")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /download passwords/i })).toBeInTheDocument();
  });

  it("does not re-expose a finished run's passwords when reopened", async () => {
    serveImport();
    const { user } = renderHarness();
    await runImport(user);

    expect(screen.getByText("Aa1-bb-22")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^done$/i }));
    await user.click(screen.getByRole("button", { name: "Open importer" }));

    // Back at step 1, with nothing of the previous run left anywhere.
    expect(screen.getByLabelText(/csv file/i)).toBeInTheDocument();
    expect(screen.queryByText("Aa1-bb-22")).toBeNull();
    expect(screen.queryByText("Cc3-dd-44")).toBeNull();
    expect(screen.queryByRole("button", { name: /download passwords/i })).toBeNull();
    expect(screen.queryByText("2 accounts created, 1 skipped.")).toBeNull();
  });
});

describe("CsvImportDialog while the import runs", () => {
  it("cannot be cancelled or dismissed mid-import", async () => {
    let release: (() => void) | null = null;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });

    server.use(
      http.post(VALIDATE_URL, () => HttpResponse.json({ rows: [makeRow()] })),
      http.post(IMPORT_URL, async () => {
        await held;
        return HttpResponse.json({
          created: 1,
          skipped: 0,
          passwords: [{ email: "budi@example.com", temporary_password: "Kx7-aa-91" }],
          rows: [makeRow()],
        });
      })
    );

    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);
    await user.click(await screen.findByRole("button", { name: /^import 1 user$/i }));

    // In progress, and saying so.
    expect(await screen.findByRole("button", { name: /importing/i })).toBeDisabled();
    expect(screen.getByRole("button", { name: /^back$/i })).toBeDisabled();

    // Escape is the one dismissal a modal grants for free; it must not
    // leave a half-finished import behind.
    await user.keyboard("{Escape}");
    expect(screen.getByRole("button", { name: /importing/i })).toBeInTheDocument();

    release!();
    expect(await screen.findByText(/1 account created/i)).toBeInTheDocument();
  });
});

describe("AdminUsersScreen header", () => {
  it("opens the importer from the Import from CSV button", async () => {
    const TEST_ADMIN = { ...TEST_STUDENT, id: "admin-1", role: "admin" };
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
      http.get(`${API}/admin/users/summary`, () =>
        HttpResponse.json({
          pending: 0, active: 0, rejected: 0, suspended: 0,
          teachers: 0, students: 0, admins: 0, classes: 0,
        })
      ),
      http.get(`${API}/admin/users`, () => HttpResponse.json([]))
    );

    const Wrapper = withQueryClient();
    render(
      <Wrapper>
        <AdminUsersScreen initialStatus="all" />
      </Wrapper>
    );

    const user = userEvent.setup();
    const importButton = await screen.findByRole("button", { name: /import from csv/i });
    // The existing Add user button is untouched — asserted before the
    // modal opens, which aria-hides the rest of the screen.
    expect(screen.getByRole("button", { name: /add user/i })).toBeInTheDocument();

    await user.click(importButton);

    expect(await screen.findByLabelText(/csv file/i)).toBeInTheDocument();
  });
});

// D-021: the password column is optional. The preview says which rows
// bring their own and which get a generated one, never the password itself.
describe("CsvImportDialog password column", () => {
  it("names the optional column in the requirements", async () => {
    const { user } = renderHarness();
    await openDialog(user);
    expect(screen.getByText(/optionally a/i)).toHaveTextContent(/password column/i);
  });

  const cases = [
    { name: "a row with its own password", fromFile: true, label: "From file" },
    { name: "a row without one", fromFile: false, label: "Generated" },
  ];
  for (const c of cases) {
    it(`marks ${c.name}`, async () => {
      server.use(
        http.post(VALIDATE_URL, () => HttpResponse.json({ rows: [makeRow({ password_from_file: c.fromFile })] }))
      );
      const { user } = renderHarness();
      await openDialog(user);
      await uploadAndCheck(user, "full_name,email,id,role,password\nBudi Santoso,budi@example.com,2024-1,student,kelas7a2026\n");
      expect(await screen.findByRole("table")).toHaveTextContent(c.label);
      expect(screen.queryByText("kelas7a2026")).toBeNull();
    });
  }

  it("shows the API's password rule as the row's problem", async () => {
    const rule = "Password needs at least 8 characters, with letters and digits.";
    server.use(
      http.post(VALIDATE_URL, () =>
        HttpResponse.json({ rows: [makeRow({ password_from_file: true, problem: rule })] })
      )
    );
    const { user } = renderHarness();
    await openDialog(user);
    await uploadAndCheck(user);
    expect(await screen.findByText(rule)).toBeInTheDocument();
  });
});
