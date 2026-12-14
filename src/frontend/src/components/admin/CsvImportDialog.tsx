"use client";

import { useEffect, useRef, useState } from "react";
import { Download } from "lucide-react";
import type { UseMutationResult } from "@tanstack/react-query";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { getErrorMessage } from "@/lib/errors";
import type { ImportPreview, ImportResult, ImportRow } from "@/types/admin.types";

const MAX_ROWS = 500;

/** The four columns the API requires, in its own spelling. */
const COLUMNS = "full_name,email,id,role";
/** D-021: optional; a row without one gets a generated password. */
const PASSWORD_COLUMN = "password";

// Enough RFC 4180 to be safe: a name, and especially a server's problem
// message, can hold a comma or a quote.
function csvCell(value: string | number): string {
  const text = String(value);
  return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

function toCsv(header: string[], rows: (string | number)[][]): string {
  return [header, ...rows].map((row) => row.map(csvCell).join(",")).join("\n") + "\n";
}

// One row with its own password and one without, so the template shows
// that the column may be left empty.
const TEMPLATE_CSV = toCsv(
  ["full_name", "email", "id", "role", "password"],
  [
    ["Budi Santoso", "budi.santoso@school.sch.id", "2024-0001", "student", "Kelas7a2026"],
    ["Siti Rahayu", "siti.rahayu@school.sch.id", "T-0014", "teacher", ""],
  ]
);

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

interface CsvImportDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * Creates many accounts from one CSV, in three steps: pick the file, read
 * the API's verdict on every line, then import and save the temporary
 * passwords.
 *
 * Two facts about the API shape the whole component. The import is slow —
 * one bcrypt hash per account, so a full file runs for about 40 seconds —
 * and it is not transactional, so every way of dismissing this dialog is
 * closed off while it runs: an admin who believes they cancelled a
 * half-finished import is the worst outcome there is. And the temporary
 * passwords come back exactly once: they are not stored, not logged, and
 * no route re-serves them, so the download is built here out of the
 * response already in hand.
 *
 * The wizard's own state lives in CsvImportWizard, which Radix unmounts
 * whenever the dialog closes. That is deliberate: it is what guarantees a
 * finished run's passwords are gone — not merely hidden — the next time
 * the dialog is opened.
 */
export function CsvImportDialog({ open, onOpenChange }: CsvImportDialogProps) {
  const { validateImport, importUsers } = useUserAdmin();
  const importing = importUsers.isPending;

  // The mutations outlive the unmounted wizard, so a closing dialog clears
  // them too; otherwise the next opening could show the last run's error.
  const change = (next: boolean) => {
    if (importing) return;
    if (!next) {
      validateImport.reset();
      importUsers.reset();
    }
    onOpenChange(next);
  };

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent
        className="max-w-[760px] gap-4 p-5"
        // A stray click outside must never abandon a running import, nor
        // throw away passwords that cannot be fetched a second time.
        onInteractOutside={(e) => e.preventDefault()}
        // Escape stays the ordinary way out of the first two steps. It is
        // refused while the import runs, and on the last step, where
        // isSuccess means the one copy of the passwords is on screen.
        onEscapeKeyDown={(e) => {
          if (importing || importUsers.isSuccess) e.preventDefault();
        }}
      >
        <CsvImportWizard
          validateImport={validateImport}
          importUsers={importUsers}
          onDone={() => change(false)}
        />
      </DialogContent>
    </Dialog>
  );
}

interface CsvImportWizardProps {
  validateImport: UseMutationResult<ImportPreview, Error, string>;
  importUsers: UseMutationResult<ImportResult, Error, string>;
  onDone: () => void;
}

function CsvImportWizard({ validateImport, importUsers, onDone }: CsvImportWizardProps) {
  const [fileName, setFileName] = useState<string | null>(null);
  const [csv, setCsv] = useState("");
  const [readError, setReadError] = useState<string | null>(null);
  const [preview, setPreview] = useState<ImportRow[] | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);

  // An object URL outlives the element that used it, so each one handed
  // out is remembered and released when this wizard goes away — by then
  // the browser has already taken the file.
  const objectUrls = useRef<string[]>([]);
  useEffect(
    () => () => {
      objectUrls.current.forEach((url) => URL.revokeObjectURL(url));
      objectUrls.current = [];
    },
    []
  );

  const importing = importUsers.isPending;
  const step: "upload" | "preview" | "done" =
    result !== null ? "done" : preview !== null ? "preview" : "upload";

  const download = (filename: string, contents: string) => {
    const url = URL.createObjectURL(new Blob([contents], { type: "text/csv;charset=utf-8" }));
    objectUrls.current.push(url);
    const link = document.createElement("a");
    link.href = url;
    link.download = filename;
    link.click();
  };

  const pickFile = async (file: File | undefined) => {
    setReadError(null);
    validateImport.reset();
    if (!file) {
      setFileName(null);
      setCsv("");
      return;
    }
    try {
      // The API takes the file's text as a JSON string field; there is no
      // multipart route to post the file itself to.
      const text = await file.text();
      setFileName(file.name);
      setCsv(text);
    } catch {
      setFileName(null);
      setCsv("");
      setReadError("That file could not be read. Try saving it again as CSV.");
    }
  };

  const check = () =>
    validateImport.mutate(csv, { onSuccess: (data) => setPreview(data.rows) });

  const commit = () => importUsers.mutate(csv, { onSuccess: setResult });

  const rows = preview ?? [];
  const ready = rows.filter((row) => row.problem === "").length;
  const broken = rows.length - ready;
  const skippedRows = (result?.rows ?? []).filter((row) => row.problem !== "");

  const downloadPasswords = () => {
    if (!result) return;
    download(
      "user-import-passwords.csv",
      toCsv(
        ["email", "temporary_password"],
        result.passwords.map((entry) => [entry.email, entry.temporary_password])
      )
    );
  };

  const downloadSkipped = () =>
    download(
      "user-import-skipped-rows.csv",
      toCsv(
        ["full_name", "email", "id", "role", "problem"],
        skippedRows.map((row) => [row.full_name, row.email, row.id_number, row.role, row.problem])
      )
    );

  return (
    <>
      {/* While the import runs the header's close button is inert as well
          as dim: the pointer cannot reach it, and the keyboard's Enter
          routes through the dialog's own onOpenChange, which refuses. */}
      <DialogHeader
        className={importing ? "[&>button]:pointer-events-none [&>button]:opacity-40" : undefined}
      >
        <DialogTitle>{step === "done" ? "Import finished" : "Import users from CSV"}</DialogTitle>
        <DialogDescription>
          {step === "upload" &&
            "Upload a CSV of students and teachers. Nothing is created until you have seen what the file contains."}
          {step === "preview" &&
            `${fileName ?? "The file"} was checked line by line. Only the rows marked ready will be created.`}
          {step === "done" &&
            "Save the temporary passwords below before you close this. They cannot be shown again."}
        </DialogDescription>
      </DialogHeader>

      {step === "upload" && (
        <>
          <div className="flex flex-col gap-2 rounded-lg bg-accent px-4 py-3 text-accent-foreground">
            <span className="type-label">What the file needs</span>
            <ul className="flex list-disc flex-col gap-1 pl-4 leading-normal">
              <li>
                A header row with the columns <code className="font-mono">{COLUMNS}</code>.
              </li>
              <li>
                Optionally a <code className="font-mono">{PASSWORD_COLUMN}</code> column: at least 8
                characters, with letters and digits. A row without one gets a generated password.
              </li>
              <li>
                A <code className="font-mono">role</code> of{" "}
                <code className="font-mono">teacher</code> or{" "}
                <code className="font-mono">student</code> on every row.
              </li>
              <li>At most {MAX_ROWS} rows. Split a longer list and import it in parts.</li>
            </ul>
          </div>

          <div className="flex flex-col gap-1.5">
            <label htmlFor="csv-import-file" className="type-label">
              CSV file
            </label>
            <Input
              id="csv-import-file"
              type="file"
              accept=".csv,text/csv"
              className="h-auto py-1.5"
              onChange={(e) => void pickFile(e.target.files?.[0])}
            />
          </div>

          <Alert variant="warning">
            Creating accounts is slow: each password is hashed separately, so a full {MAX_ROWS}-row
            file runs for about a minute. Leave this window open until it finishes — there is no
            progress to show, and a part-finished import is not undone.
          </Alert>

          {readError && <Alert variant="error">{readError}</Alert>}
          {validateImport.error && (
            <Alert variant="error">
              {getErrorMessage(validateImport.error, "That file could not be checked.")}
            </Alert>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2">
            <Button
              variant="secondary"
              onClick={() => download("user-import-template.csv", TEMPLATE_CSV)}
            >
              <Download />
              Download CSV template
            </Button>
            <div className="flex gap-2">
              <Button variant="secondary" onClick={onDone}>
                Cancel
              </Button>
              <Button disabled={!csv || validateImport.isPending} onClick={check}>
                {validateImport.isPending ? "Checking..." : "Check the file"}
              </Button>
            </div>
          </div>
        </>
      )}

      {step === "preview" && (
        <>
          {rows.length === 0 ? (
            <EmptyState>That file has no rows to import.</EmptyState>
          ) : (
            <>
              <p className="font-semibold text-foreground">
                {`${ready} ready, ${broken} ${broken === 1 ? "needs" : "need"} a fix`}
              </p>
              <Table containerClassName="max-h-[320px]">
                <TableHeader>
                  <TableRow>
                    <TableHead>Line</TableHead>
                    <TableHead>Name</TableHead>
                    <TableHead>Email</TableHead>
                    <TableHead>School ID</TableHead>
                    <TableHead>Role</TableHead>
                    <TableHead>Password</TableHead>
                    <TableHead>Verdict</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => (
                    <TableRow
                      key={row.line}
                      // One attribute carries both the tint and the
                      // meaning: a row with a problem is not imported.
                      data-problem={row.problem ? "true" : undefined}
                      className="data-[problem=true]:bg-destructive-soft"
                    >
                      <TableCell className="font-mono text-xs">{row.line}</TableCell>
                      <TableCell>{row.full_name || "—"}</TableCell>
                      <TableCell>{row.email || "—"}</TableCell>
                      <TableCell className="font-mono text-xs">{row.id_number || "—"}</TableCell>
                      <TableCell>{row.role || "—"}</TableCell>
                      <TableCell className="whitespace-nowrap text-muted-foreground">
                        {row.password_from_file ? "From file" : "Generated"}
                      </TableCell>
                      <TableCell>
                        {row.problem ? (
                          <span className="font-medium text-destructive">{row.problem}</span>
                        ) : (
                          <Badge variant="success">Ready</Badge>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </>
          )}

          {broken > 0 && (
            <Alert variant="warning">
              {plural(broken, "row", "rows")} will be skipped. You can download them afterwards,
              fix them and import them again.
            </Alert>
          )}

          {importing && (
            <Alert variant="neutral">
              Creating {plural(ready, "account", "accounts")}. This can take about a minute and
              cannot be stopped partway — please keep this window open.
            </Alert>
          )}

          {importUsers.error && (
            <Alert variant="error">
              {getErrorMessage(importUsers.error, "The import could not be completed.")}
            </Alert>
          )}

          <div className="flex flex-wrap justify-end gap-2">
            <Button
              variant="secondary"
              disabled={importing}
              onClick={() => {
                setPreview(null);
                importUsers.reset();
              }}
            >
              Back
            </Button>
            <Button disabled={ready === 0 || importing} onClick={commit}>
              {importing ? "Importing... do not close" : `Import ${plural(ready, "user", "users")}`}
            </Button>
          </div>
        </>
      )}

      {step === "done" && result && (
        <>
          <Alert variant="success">
            {`${plural(result.created, "account", "accounts")} created, ${result.skipped} skipped.`}
          </Alert>

          <Alert variant="error">
            These passwords, from the file or generated, are shown once. They are not stored
            anywhere and no one can look them up again — download them now, then hand each one to
            its owner. Everybody must set their own password at first sign-in.
          </Alert>

          {result.passwords.length > 0 && (
            <>
              <Table containerClassName="max-h-[240px]">
                <TableHeader>
                  <TableRow>
                    <TableHead>Email</TableHead>
                    <TableHead>Temporary password</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {result.passwords.map((entry) => (
                    <TableRow key={entry.email}>
                      <TableCell>{entry.email}</TableCell>
                      <TableCell className="font-mono tracking-[0.06em] select-all">
                        {entry.temporary_password}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              <Button onClick={downloadPasswords}>
                <Download />
                Download passwords ({result.passwords.length})
              </Button>
            </>
          )}

          {skippedRows.length > 0 && (
            <div className="flex flex-col gap-2 rounded-lg bg-neutral-soft px-4 py-3">
              <span className="type-label">
                {plural(skippedRows.length, "skipped row", "skipped rows")}
              </span>
              <p className="leading-normal text-ink-subtle">
                No account was created for these. The downloaded file keeps a{" "}
                <code className="font-mono">problem</code> column saying what to change, so you can
                fix the rows and import them again.
              </p>
              <Button variant="secondary" className="self-start" onClick={downloadSkipped}>
                <Download />
                Download the skipped rows
              </Button>
            </div>
          )}

          <div className="flex justify-end">
            <Button variant="secondary" onClick={onDone}>
              Done
            </Button>
          </div>
        </>
      )}
    </>
  );
}
