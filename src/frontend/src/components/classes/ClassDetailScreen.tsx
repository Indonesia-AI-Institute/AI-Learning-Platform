"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, KeyRound, MessageSquare, Pencil, Plus, Trash2, Upload } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { BackLink, Initial, SearchBar, TypeToConfirmDialog } from "@/components/admin/CatalogParts";
import { ClassDeleteDialog } from "@/components/admin/ClassDeleteDialog";
import { ClassFormDialog } from "@/components/admin/ClassFormDialog";
import { InviteCodeDialog } from "@/components/admin/InviteCodeDialog";
import { MaterialUploadDialog } from "@/components/admin/MaterialUploadDialog";
import { ClassChatsTab } from "@/components/classes/ClassChatsTab";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { UserStatusBadge } from "@/components/admin/UserStatusBadge";
import { TaskEditorDialog } from "@/components/tasks/TaskEditorDialog";
import { Alert } from "@/components/ui/alert";
import { IdTag } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Pagination } from "@/components/ui/pagination";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { catalogKeys, detailRoutes, useClassMutations, useMaterialMutations, useTaskMutations } from "@/hooks/useCatalog";
import {
  fileType, formatBytes, formatDate, formatDay, formatDue, includesTerm, MATERIAL_BADGE, plural,
} from "@/lib/catalog";
import { getErrorMessage, isForbidden } from "@/lib/errors";
import { NoAccess } from "@/components/layout/NoAccess";
import { instructionsText } from "@/lib/richText";
import { cn } from "@/lib/utils";
import type { AdminClass, AdminTask, ClassMaterial, ClassScope, ClassStudent } from "@/types/catalog.types";

/** The table's excerpt: text only, first 140 characters (plan, D-012). */
function excerpt(description: string | null): string {
  const text = instructionsText(description);
  return text.length > 140 ? `${text.slice(0, 139)}…` : text;
}

const TABLE_SIZES = [10, 20, 50];
const ENDED = "This class has ended.";
const ENDED_NOTE = "This class has ended. You can read it, review chats and revise ICAP levels, and extend the end date.";
type Tab = "students" | "tasks" | "materials" | "chats";

// One class detail for the admin (`/admin/classes/[id]`, D-008) and the
// owner teacher (`/classes/[id]`, WP-8, D-030): the Admin-ClassDetail and
// Teacher-ClassDetail designs with the PRD's behaviour. The scope picks
// the routes; the API admits only the owner or an admin.
export function ClassDetailScreen({ classId, scope, enabled = true }: { classId: string; scope: ClassScope; enabled?: boolean }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const routes = detailRoutes(scope);
  const [editing, setEditing] = useState<AdminClass | null>(null);
  const [deleting, setDeleting] = useState<AdminClass | null>(null);
  const [inviting, setInviting] = useState<AdminClass | null>(null);
  const [tab, setTab] = useState<Tab>("students");
  // "Chats (n)" opens the Chats tab filtered to its task (T-9); the key
  // starts the tab afresh with that filter.
  const [chatTask, setChatTask] = useState({ id: "", key: 0 });
  const listHref = scope === "admin" ? "/admin/classes" : "/classes";

  const klass = useQuery({ queryKey: catalogKeys.class(classId), queryFn: () => routes.getClass(classId), enabled });
  const students = useQuery({ queryKey: catalogKeys.students(classId), queryFn: () => routes.listStudents(classId), enabled });
  const tasks = useQuery({ queryKey: catalogKeys.tasks(classId), queryFn: () => routes.listTasks(classId), enabled });
  const materials = useQuery({ queryKey: catalogKeys.materials(classId), queryFn: () => routes.listMaterials(classId), enabled });
  const chatCount = tasks.data?.reduce((n, t) => n + t.chats_count, 0);

  const k = klass.data;
  // CLS-STATE (WP-17): an Ended class is read only for its teacher, who can
  // still review chats, revise ICAP and extend the end date. Admins keep
  // every control.
  const locked = scope === "teacher" && k?.state === "ended";
  return (
    <DashboardLayout title="Classes">
      <div className="space-y-2">
        <BackLink href={listHref}>All classes</BackLink>
        {klass.isError && isForbidden(klass.error) ? (
          <NoAccess />
        ) : klass.isError ? (
          <Alert variant="error">{getErrorMessage(klass.error, "The class could not be loaded.")}</Alert>
        ) : !k ? (
          <EmptyState>Loading class...</EmptyState>
        ) : (
          <>
            <header className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex min-w-0 flex-[1_1_480px] flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="font-display text-xl leading-tight font-bold tracking-[-0.02em] text-primary">{k.name}</h2>
                  <ClassStateBadge state={k.state} />
                  <IdTag>ID {k.code}</IdTag>
                </div>
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-subtle">
                  <span className="inline-flex items-center gap-1.5 font-semibold text-foreground">
                    <Initial name={k.owner.full_name} className="size-[22px]" />{k.owner.full_name}
                  </span>
                  <span className="tabular-nums">{formatDay(k.start_date)} to {formatDay(k.end_date)}</span>
                  {k.description && <span>{k.description}</span>}
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-1.5">
                <Button variant="secondary" size="icon" aria-label="Edit class" title="Edit" onClick={() => setEditing(k)}><Pencil /></Button>
                <Button variant="secondary" size="icon" className="text-destructive" aria-label="Delete class" title={locked ? ENDED : "Delete"}
                  disabled={locked} onClick={() => setDeleting(k)}><Trash2 /></Button>
                <Button onClick={() => setInviting(k)}><KeyRound />Get Invitation Code</Button>
              </div>
            </header>
            {locked && <Alert variant="neutral">{ENDED_NOTE}</Alert>}

            <Tabs value={tab} onValueChange={(v) => setTab(v as Tab)}>
              <TabsList>
                <TabsTrigger value="students">Students <TabsCount>{students.data?.length ?? k.student_count}</TabsCount></TabsTrigger>
                <TabsTrigger value="tasks">Tasks <TabsCount>{tasks.data?.length ?? k.task_count}</TabsCount></TabsTrigger>
                <TabsTrigger value="materials">Materials <TabsCount>{materials.data?.length ?? k.material_count}</TabsCount></TabsTrigger>
                <TabsTrigger value="chats">Chats <TabsCount>{chatCount ?? 0}</TabsCount></TabsTrigger>
              </TabsList>
              <TabsContent value="students">
                <StudentsTab scope={scope} klass={k} locked={locked} students={students.data} isLoading={students.isLoading} isError={students.isError}
                  onInvite={() => setInviting(k)} />
              </TabsContent>
              <TabsContent value="tasks">
                <TasksTab scope={scope} locked={locked} classId={k.id} className={k.name} tasks={tasks.data} isLoading={tasks.isLoading} isError={tasks.isError}
                  onReloadTasks={async () => (await tasks.refetch()).data ?? []}
                  onChats={(taskId) => { setChatTask((c) => ({ id: taskId, key: c.key + 1 })); setTab("chats"); }} />
              </TabsContent>
              <TabsContent value="materials">
                <MaterialsTab scope={scope} locked={locked} classId={k.id} materials={materials.data} isLoading={materials.isLoading} isError={materials.isError} />
              </TabsContent>
              <TabsContent value="chats">
                <ClassChatsTab key={chatTask.key} classId={k.id} tasks={tasks.data} initialTaskId={chatTask.id} />
              </TabsContent>
            </Tabs>
          </>
        )}
      </div>

      <ClassFormDialog scope={scope} klass={editing} onOpenChange={(o) => !o && setEditing(null)} />
      <ClassDeleteDialog scope={scope} klass={deleting} onOpenChange={(o) => !o && setDeleting(null)} onDeleted={() => router.push(listHref)} />
      {/* TS-3: students who joined show up once the code is shared. */}
      <InviteCodeDialog scope={scope} klass={inviting} onOpenChange={(o) => {
        if (!o) { setInviting(null); queryClient.invalidateQueries({ queryKey: catalogKeys.students(classId) }); }
      }} />
    </DashboardLayout>
  );
}

function usePaged<T>(items: T[] | undefined, match: (item: T, term: string) => boolean) {
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const matching = (items ?? []).filter((i) => match(i, query));
  return {
    query, matching,
    rows: matching.slice((page - 1) * pageSize, page * pageSize),
    search: (t: string) => { setQuery(t); setPage(1); },
    pager: {
      page, pageSize, total: matching.length, onPageChange: setPage, pageSizeOptions: TABLE_SIZES,
      onPageSizeChange: (n: number) => { setPageSize(n); setPage(1); },
    },
  };
}

// PRD T-5: Student ID, Student, Literacy Score, remove action.
function StudentsTab({ scope, klass, locked, students, isLoading, isError, onInvite }: {
  scope: ClassScope; klass: AdminClass; locked: boolean; students: ClassStudent[] | undefined; isLoading: boolean; isError: boolean; onInvite: () => void;
}) {
  const list = usePaged(students, (s, t) => includesTerm(t, s.full_name, s.id_number));
  const [removing, setRemoving] = useState<ClassStudent | null>(null);
  const { removeStudent } = useClassMutations(scope);

  return (
    <div className="space-y-3">
      <SearchBar label="Search students" placeholder="Search by student name or ID" applied={list.query} onSearch={list.search} />
      {isLoading ? (
        <EmptyState>Loading students...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Students could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>
          {list.query ? "No students match." : (
            <span className="flex flex-col items-center gap-2">
              No students yet. Share the invitation code to let students join.
              <Button variant="secondary" size="sm" onClick={onInvite}>Invitation</Button>
            </span>
          )}
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[120px]">Student ID</TableHead>
              <TableHead>Student</TableHead>
              <TableHead className="w-[160px]">Literacy Score</TableHead>
              <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.rows.map((s) => (
              <TableRow key={s.student_id}>
                <TableCell className="font-mono text-xs">{s.id_number ?? "—"}</TableCell>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <Initial name={s.full_name} className="size-[30px] text-[11px]" />
                    <span className="font-semibold text-foreground">{s.full_name}</span>
                    {s.status === "suspended" && <UserStatusBadge status="suspended" />}
                  </div>
                </TableCell>
                <TableCell>
                  {s.literacy_score !== null
                    ? <strong className="text-foreground">{s.literacy_score}%</strong>
                    : s.literacy_grading
                      ? <span className="font-semibold text-ink-subtle">Grading</span>
                      : <span className="font-semibold text-ink-subtle">Literacy test not taken</span>}
                </TableCell>
                <TableCell>
                  <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Remove ${s.full_name} from class`}
                    title={locked ? ENDED : "Remove from class"} disabled={locked} onClick={() => setRemoving(s)}>
                    <Trash2 />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {list.matching.length > 0 && <Pagination {...list.pager} noun="students" />}

      <TypeToConfirmDialog
        key={removing?.student_id ?? "none"}
        open={removing !== null}
        onOpenChange={(o) => { if (!o) { setRemoving(null); removeStudent.reset(); } }}
        title="Remove student from class"
        boxed
        description={removing && (
          <>Remove {removing.full_name}{removing.id_number ? ` (${removing.id_number})` : ""} from {klass.name}? They lose access to this
            class and its tasks. Their past chats and literacy results are kept. The student account is not deleted.</>
        )}
        word="confirm"
        confirmLabel="Remove student"
        pending={removeStudent.isPending}
        error={removeStudent.error}
        onConfirm={() => removing && removeStudent.mutate(
          { classId: klass.id, studentId: removing.student_id },
          { onSuccess: () => setRemoving(null) },
        )}
      />
    </div>
  );
}

// PRD T-7: Task, Tutor agent, Due, actions; newest first (the API's order).
function TasksTab({ scope, locked, classId, className, tasks, isLoading, isError, onChats, onReloadTasks }: {
  scope: ClassScope; locked: boolean; classId: string; className: string; tasks: AdminTask[] | undefined; isLoading: boolean; isError: boolean;
  onChats: (taskId: string) => void; onReloadTasks: () => Promise<AdminTask[]>;
}) {
  // Instructions are HTML (D-009): search and the excerpt use their text.
  const list = usePaged(tasks, (t, term) => includesTerm(term, t.title, instructionsText(t.description)));
  const [deleting, setDeleting] = useState<AdminTask | null>(null);
  // "new", a task being edited, or null when the editor is closed.
  const [editing, setEditing] = useState<AdminTask | "new" | null>(null);
  const { create, update, remove } = useTaskMutations(classId, scope);

  return (
    <div className="space-y-2.5 pt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <SearchBar className="flex-[1_1_320px]" label="Search tasks by title or instructions" placeholder="Search tasks by title or instructions"
          applied={list.query} onSearch={list.search} />
        <Button disabled={locked} title={locked ? ENDED : undefined} onClick={() => setEditing("new")}><Plus />New task</Button>
      </div>
      {isLoading ? (
        <EmptyState>Loading tasks...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Tasks could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>
          {list.query ? "No tasks match your search." : (
            <span className="flex flex-col items-center gap-2">
              No tasks yet. Add the first task for this class.
              {!locked && <Button variant="secondary" size="sm" onClick={() => setEditing("new")}>New task</Button>}
            </span>
          )}
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Task</TableHead>
              <TableHead className="w-[150px]">Tutor agent</TableHead>
              <TableHead className="w-[130px]">Due</TableHead>
              <TableHead className="w-[200px]"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.rows.map((t) => (
              <TableRow key={t.id}>
                <TableCell className="max-w-0">
                  <p className="font-semibold text-foreground">{t.title}</p>
                  <p className="truncate text-xs text-ink-subtle">{excerpt(t.description) || "No instructions yet."}</p>
                </TableCell>
                <TableCell>
                  <span className="rounded-full bg-neutral-soft px-2 py-px text-2xs font-semibold text-ink-body">{t.agent_name}</span>
                </TableCell>
                <TableCell className={cn("text-xs", !t.due_date && "text-ink-subtle")}>
                  {t.due_date ? formatDue(t.due_date) : "No due date"}
                </TableCell>
                <TableCell>
                  <div className="flex justify-end gap-1">
                    {/* PRD T-9, TS-6: n counts students who started (still enrolled, TS-7). */}
                    <Button variant="soft" size="sm" className="min-w-[100px]" aria-label={`Show chats for ${t.title}`}
                      title="Show all student chats for this task" onClick={() => onChats(t.id)}>
                      <MessageSquare />Chats ({t.chats_count})
                    </Button>
                    <Button variant="secondary" size="icon-sm" aria-label={`Edit ${t.title}`} title={locked ? ENDED : "Edit task"} disabled={locked} onClick={() => setEditing(t)}>
                      <Pencil />
                    </Button>
                    <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Delete ${t.title}`}
                      title={locked ? ENDED : "Delete task"} disabled={locked} onClick={() => setDeleting(t)}>
                      <Trash2 />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {list.matching.length > 0 && <Pagination {...list.pager} noun="tasks" />}

      <TaskEditorDialog
        key={editing === null ? "closed" : editing === "new" ? "new" : editing.id}
        open={editing !== null}
        onOpenChange={(o) => { if (!o) setEditing(null); }}
        classId={classId}
        className={className}
        task={editing !== null && editing !== "new" ? editing : undefined}
        onSubmit={(values) =>
          editing !== null && editing !== "new"
            // The version loaded: the API answers 409 if it changed since (PRD p.35).
            ? update.mutateAsync({ id: editing.id, data: { ...values, expected_updated_at: editing.updated_at } })
            : create.mutateAsync(values)}
        onReload={async () => {
          if (editing === null || editing === "new") return;
          const fresh = (await onReloadTasks()).find((t) => t.id === editing.id);
          // Deleted meanwhile: nothing to edit any more.
          setEditing(fresh ?? null);
        }}
      />

      {/* PRD TS-5: the confirmation says how many student chats go with the task. */}
      <TypeToConfirmDialog
        key={deleting?.id ?? "none"}
        open={deleting !== null}
        onOpenChange={(o) => { if (!o) { setDeleting(null); remove.reset(); } }}
        title="Delete this task?"
        description={deleting && (
          <><strong className="text-foreground">{deleting.title}</strong>{" "}
            {deleting.chats_count > 0
              ? <>and {plural(deleting.chats_count, "student chat")} about it will be deleted.</>
              : <>will be deleted. No student has chatted about it yet.</>}{" "}
            This cannot be undone.</>
        )}
        word="confirm"
        confirmLabel="Delete task"
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      />
    </div>
  );
}

// PRD T-10, T-11: Type, File, Size, Added by, Added; download and delete; no indexing.
function MaterialsTab({ scope, locked, classId, materials, isLoading, isError }: {
  scope: ClassScope; locked: boolean; classId: string; materials: ClassMaterial[] | undefined; isLoading: boolean; isError: boolean;
}) {
  const list = usePaged(materials, (m, t) => includesTerm(t, m.file_name));
  const [uploading, setUploading] = useState(false);
  const [deleting, setDeleting] = useState<ClassMaterial | null>(null);
  const [downloadError, setDownloadError] = useState<unknown>(null);
  const { remove } = useMaterialMutations(classId, scope);

  const download = async (m: ClassMaterial) => {
    setDownloadError(null);
    try {
      const url = URL.createObjectURL(await detailRoutes(scope).downloadMaterial(m.id));
      const a = document.createElement("a");
      a.href = url;
      a.download = m.file_name;
      a.click();
      URL.revokeObjectURL(url);
    } catch (error) {
      setDownloadError(error);
    }
  };

  return (
    <div className="space-y-2.5 pt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <SearchBar className="flex-[1_1_320px]" label="Search materials by file name" placeholder="Search materials by file name"
          applied={list.query} onSearch={list.search} />
        <Button disabled={locked} title={locked ? ENDED : undefined} onClick={() => setUploading(true)}><Upload />Upload materials</Button>
      </div>
      <p className="text-xs text-ink-subtle">
        Accepted: PDF, Word (.docx), PowerPoint (.pptx), Excel (.xlsx), plain text (.txt) and images (.png, .jpg), up to 25 MB each. Materials are shared with every student in this class.
      </p>
      {downloadError ? <Alert variant="error">{getErrorMessage(downloadError, "The file could not be downloaded.")}</Alert> : null}
      {isLoading ? (
        <EmptyState>Loading materials...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Materials could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>
          {list.query ? "No files match your search." : (
            <span className="flex flex-col items-center gap-2">
              No files yet.
              {!locked && <Button variant="secondary" size="sm" onClick={() => setUploading(true)}>Upload</Button>}
            </span>
          )}
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[60px]">Type</TableHead>
              <TableHead>File</TableHead>
              <TableHead className="w-[80px]">Size</TableHead>
              <TableHead>Added by</TableHead>
              <TableHead className="w-[110px]">Added</TableHead>
              <TableHead className="w-[80px]"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.rows.map((m) => {
              const ext = m.file_type || fileType(m.file_name);
              return (
                <TableRow key={m.id}>
                  <TableCell>
                    <span className={cn("rounded-md px-1.5 py-0.5 font-mono text-[10px] font-medium tracking-[0.04em] uppercase", MATERIAL_BADGE[ext] ?? MATERIAL_BADGE.txt)}>
                      {ext}
                    </span>
                  </TableCell>
                  <TableCell className="font-semibold break-all text-foreground">{m.file_name}</TableCell>
                  <TableCell className="text-ink-subtle">{formatBytes(m.size_bytes)}</TableCell>
                  <TableCell className="text-ink-subtle">{m.added_by_name ?? "Unknown"}</TableCell>
                  <TableCell className="text-ink-subtle">{formatDate(m.created_at)}</TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <Button variant="secondary" size="icon-sm" aria-label={`Download ${m.file_name}`} title="Download file" onClick={() => download(m)}>
                        <Download />
                      </Button>
                      <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Delete ${m.file_name}`}
                        title={locked ? ENDED : "Delete file"} disabled={locked} onClick={() => setDeleting(m)}>
                        <Trash2 />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
      {list.matching.length > 0 && <Pagination {...list.pager} noun="files" />}

      <MaterialUploadDialog scope={scope} classId={classId} open={uploading} onOpenChange={setUploading} />
      {/* PRD T-11: the tutor does not read files, so only students lose it (D-008). */}
      <TypeToConfirmDialog
        key={deleting?.id ?? "none"}
        open={deleting !== null}
        onOpenChange={(o) => { if (!o) { setDeleting(null); remove.reset(); } }}
        title="Delete this file?"
        description={deleting && (
          <><strong className="text-foreground">{deleting.file_name}</strong> will no longer be available to students. This cannot be undone.</>
        )}
        word="confirm"
        confirmLabel="Delete file"
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      />
    </div>
  );
}
