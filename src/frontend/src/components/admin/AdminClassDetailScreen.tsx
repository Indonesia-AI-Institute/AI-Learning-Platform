"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Download, KeyRound, MessageSquare, Pencil, Plus, Trash2, Upload } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import {
  BackLink, IcapLegend, IcapMeter, Initial, SearchBar, TypeToConfirmDialog,
} from "@/components/admin/CatalogParts";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { ClassDeleteDialog } from "@/components/admin/ClassDeleteDialog";
import { ClassFormDialog } from "@/components/admin/ClassFormDialog";
import { InviteCodeDialog } from "@/components/admin/InviteCodeDialog";
import { MaterialUploadDialog } from "@/components/admin/MaterialUploadDialog";
import { TaskEditorDialog } from "@/components/tasks/TaskEditorDialog";
import { Alert } from "@/components/ui/alert";
import { IdTag } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { Pagination } from "@/components/ui/pagination";
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { catalogKeys, useClassMutations, useMaterialMutations, useTaskMutations } from "@/hooks/useCatalog";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import {
  fileType, formatBytes, formatDate, formatDateTime, formatDay, formatDue, includesTerm, MATERIAL_BADGE, plural,
} from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import { instructionsText } from "@/lib/richText";
import { cn } from "@/lib/utils";
import { catalogService } from "@/services/catalog.service";
import type { AdminClass, AdminTask, ClassChat, ClassMaterial, ClassStudent } from "@/types/catalog.types";

/** The admin table's excerpt: text only, first 140 characters (plan, D-012). */
function excerpt(description: string | null): string {
  const text = instructionsText(description);
  return text.length > 140 ? `${text.slice(0, 139)}…` : text;
}

const ICAP_NOTE = "ICAP levels will appear here once prompt classification is switched on.";
const TABLE_SIZES = [10, 20, 50];

// Layout from the admin class detail design. Not shown yet (D-008): the
// Chats tab and each task's "Chats (n)" until WP-6, and New task / Edit task
// until the task editor (D-009) is built.
export function AdminClassDetailScreen({ classId }: { classId: string }) {
  const { allowed } = useRequireAdmin();
  const router = useRouter();
  const [editing, setEditing] = useState<AdminClass | null>(null);
  const [deleting, setDeleting] = useState<AdminClass | null>(null);
  const [inviting, setInviting] = useState<AdminClass | null>(null);

  const klass = useQuery({ queryKey: catalogKeys.class(classId), queryFn: () => catalogService.getClass(classId), enabled: allowed });
  const students = useQuery({
    queryKey: catalogKeys.students(classId), queryFn: () => catalogService.listStudents(classId), enabled: allowed,
  });
  const tasks = useQuery({ queryKey: catalogKeys.tasks(classId), queryFn: () => catalogService.listTasks(classId), enabled: allowed });
  const materials = useQuery({
    queryKey: catalogKeys.materials(classId), queryFn: () => catalogService.listMaterials(classId), enabled: allowed,
  });

  const k = klass.data;
  return (
    <DashboardLayout title="Classes">
      <div className="space-y-2">
        <BackLink href="/admin/classes">All classes</BackLink>
        {klass.isError ? (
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
                <Button variant="secondary" size="icon" className="text-destructive" aria-label="Delete class" title="Delete" onClick={() => setDeleting(k)}><Trash2 /></Button>
                <Button onClick={() => setInviting(k)}><KeyRound />Get Invitation Code</Button>
              </div>
            </header>

            <Tabs defaultValue="students">
              <TabsList>
                <TabsTrigger value="students">Students <TabsCount>{students.data?.length ?? k.student_count}</TabsCount></TabsTrigger>
                <TabsTrigger value="tasks">Tasks <TabsCount>{tasks.data?.length ?? k.task_count}</TabsCount></TabsTrigger>
                <TabsTrigger value="materials">Materials <TabsCount>{materials.data?.length ?? k.material_count}</TabsCount></TabsTrigger>
              </TabsList>
              <TabsContent value="students">
                <StudentsTab klass={k} students={students.data} isLoading={students.isLoading} isError={students.isError} />
              </TabsContent>
              <TabsContent value="tasks">
                <TasksTab classId={k.id} className={k.name} tasks={tasks.data} isLoading={tasks.isLoading} isError={tasks.isError} />
              </TabsContent>
              <TabsContent value="materials">
                <MaterialsTab classId={k.id} materials={materials.data} isLoading={materials.isLoading} isError={materials.isError} />
              </TabsContent>
            </Tabs>
          </>
        )}
      </div>

      <ClassFormDialog klass={editing} onOpenChange={(o) => !o && setEditing(null)} />
      <ClassDeleteDialog klass={deleting} onOpenChange={(o) => !o && setDeleting(null)} onDeleted={() => router.push("/admin/classes")} />
      <InviteCodeDialog klass={inviting} onOpenChange={(o) => !o && setInviting(null)} />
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
function StudentsTab({ klass, students, isLoading, isError }: {
  klass: AdminClass; students: ClassStudent[] | undefined; isLoading: boolean; isError: boolean;
}) {
  const list = usePaged(students, (s, t) => includesTerm(t, s.full_name, s.id_number));
  const [removing, setRemoving] = useState<ClassStudent | null>(null);
  const { removeStudent } = useClassMutations();

  return (
    <div className="space-y-3">
      <SearchBar label="Search students" placeholder="Search by student name or ID" applied={list.query} onSearch={list.search} />
      {isLoading ? (
        <EmptyState>Loading students...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Students could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>{list.query ? "No students match." : "No students yet. Share an invitation code so students can join."}</EmptyState>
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
                    title="Remove from class" onClick={() => setRemoving(s)}>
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
function TasksTab({ classId, className, tasks, isLoading, isError }: {
  classId: string; className: string; tasks: AdminTask[] | undefined; isLoading: boolean; isError: boolean;
}) {
  // Instructions are HTML (D-009): search and the excerpt use their text.
  const list = usePaged(tasks, (t, term) => includesTerm(term, t.title, instructionsText(t.description)));
  const [deleting, setDeleting] = useState<AdminTask | null>(null);
  // "new", a task being edited, or null when the editor is closed.
  const [editing, setEditing] = useState<AdminTask | "new" | null>(null);
  const { create, update, remove } = useTaskMutations(classId);

  return (
    <div className="space-y-2.5 pt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <SearchBar className="flex-[1_1_320px]" label="Search tasks by title or instructions" placeholder="Search tasks by title or instructions"
          applied={list.query} onSearch={list.search} />
        <Button onClick={() => setEditing("new")}><Plus />New task</Button>
      </div>
      {isLoading ? (
        <EmptyState>Loading tasks...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Tasks could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>{list.query ? "No tasks match your search." : "No tasks yet."}</EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Task</TableHead>
              <TableHead className="w-[150px]">Tutor agent</TableHead>
              <TableHead className="w-[130px]">Due</TableHead>
              <TableHead className="w-20"><span className="sr-only">Actions</span></TableHead>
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
                    <Button variant="secondary" size="icon-sm" aria-label={`Edit ${t.title}`} title="Edit task" onClick={() => setEditing(t)}>
                      <Pencil />
                    </Button>
                    <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Delete ${t.title}`}
                      title="Delete task" onClick={() => setDeleting(t)}>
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
            ? update.mutateAsync({ id: editing.id, data: values })
            : create.mutateAsync(values)}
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
function MaterialsTab({ classId, materials, isLoading, isError }: {
  classId: string; materials: ClassMaterial[] | undefined; isLoading: boolean; isError: boolean;
}) {
  const list = usePaged(materials, (m, t) => includesTerm(t, m.file_name));
  const [uploading, setUploading] = useState(false);
  const [deleting, setDeleting] = useState<ClassMaterial | null>(null);
  const [downloadError, setDownloadError] = useState<unknown>(null);
  const { remove } = useMaterialMutations(classId);

  const download = async (m: ClassMaterial) => {
    setDownloadError(null);
    try {
      const url = URL.createObjectURL(await catalogService.downloadMaterial(m.id));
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
        <Button onClick={() => setUploading(true)}><Upload />Upload materials</Button>
      </div>
      <p className="text-xs text-ink-subtle">
        Accepted: PDF, Word (.docx), PowerPoint (.pptx), Excel (.xlsx), plain text (.txt) and images (.png, .jpg), up to 25 MB each.
      </p>
      {downloadError ? <Alert variant="error">{getErrorMessage(downloadError, "The file could not be downloaded.")}</Alert> : null}
      {isLoading ? (
        <EmptyState>Loading materials...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Materials could not be loaded.</Alert>
      ) : list.rows.length === 0 ? (
        <EmptyState>{list.query ? "No files match your search." : "No materials yet. Upload the first file for this class."}</EmptyState>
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
                        title="Delete file" onClick={() => setDeleting(m)}>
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

      <MaterialUploadDialog classId={classId} open={uploading} onOpenChange={setUploading} />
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

/** A class's chats. Hidden until WP-6 (decided 2026-12-08); kept for it. */
export function ClassChatsTab({ klass, chats, isLoading, isError }: {
  klass: AdminClass; chats: ClassChat[] | undefined; isLoading: boolean; isError: boolean;
}) {
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [open, setOpen] = useState<ClassChat | null>(null);
  const matching = (chats ?? []).filter((c) => includesTerm(query, c.student_name, c.id_number, c.task_title));
  const rows = matching.slice((page - 1) * pageSize, page * pageSize);

  return (
    <div className="space-y-4">
      <SearchBar
        label="Search chats"
        placeholder="Search by student or task"
        applied={query}
        onSearch={(t) => { setQuery(t); setPage(1); }}
      />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <IcapLegend />
        <p className="text-xs text-ink-subtle">{ICAP_NOTE}</p>
      </div>
      {isLoading ? (
        <EmptyState>Loading chats...</EmptyState>
      ) : isError ? (
        <Alert variant="error">Chats could not be loaded.</Alert>
      ) : rows.length === 0 ? (
        <EmptyState>{query ? "No chats match your search." : "No chats yet. Chats appear here once students start a task."}</EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Student</TableHead>
              <TableHead>Task</TableHead>
              <TableHead>Prompts</TableHead>
              <TableHead>Last message</TableHead>
              <TableHead>ICAP</TableHead>
              <TableHead className="w-32 text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((c) => (
              <TableRow key={`${c.student_id}-${c.task_id}`}>
                <TableCell>
                  <div className="flex items-center gap-2.5">
                    <Initial name={c.student_name} />
                    <div className="min-w-0">
                      <p className="truncate font-semibold text-foreground">{c.student_name}</p>
                      {c.id_number && <p className="text-xs text-ink-subtle">{c.id_number}</p>}
                    </div>
                  </div>
                </TableCell>
                <TableCell>
                  <p className="text-foreground">{c.task_title}</p>
                  {c.sessions > 1 && <p className="text-xs text-ink-subtle">{plural(c.sessions, "session")}</p>}
                </TableCell>
                <TableCell>{c.prompts}</TableCell>
                <TableCell>{formatDateTime(c.last_at)}</TableCell>
                <TableCell><IcapMeter shares={c.icap} /></TableCell>
                <TableCell>
                  <div className="flex justify-end">
                    <Button variant="soft" size="sm" onClick={() => setOpen(c)}><MessageSquare />Show chat</Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {matching.length > 0 && (
        <Pagination page={page} pageSize={pageSize} total={matching.length} onPageChange={setPage}
          onPageSizeChange={(s) => { setPageSize(s); setPage(1); }} />
      )}
      <TranscriptDialog classId={klass.id} chat={open} onOpenChange={(o) => !o && setOpen(null)} />
    </div>
  );
}

function TranscriptDialog({ classId, chat, onOpenChange }: {
  classId: string; chat: ClassChat | null; onOpenChange: (open: boolean) => void;
}) {
  const transcript = useQuery({
    queryKey: ["adminClassTranscript", classId, chat?.student_id, chat?.task_id],
    queryFn: () => catalogService.getTranscript(classId, chat!.student_id, chat!.task_id),
    enabled: chat !== null,
  });
  const t = transcript.data;
  return (
    <Dialog open={chat !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[680px] p-5">
        {chat && (
          <div className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{chat.student_name} · {chat.task_title}</DialogTitle>
              <DialogDescription>
                {t ? `${t.class_name} · ` : ""}{plural(chat.prompts, "prompt")} · last message {formatDateTime(chat.last_at)}
              </DialogDescription>
            </DialogHeader>
            <div className="rounded-lg bg-muted/60 p-3">
              <div className="mb-2 flex items-center justify-between gap-2">
                <span className="type-label">ICAP for this chat</span>
                <IcapLegend />
              </div>
              <IcapMeter shares={chat.icap} emptyLabel={ICAP_NOTE} />
            </div>
            <div className="max-h-[55vh] space-y-3 overflow-auto pr-1" data-testid="transcript">
              {transcript.isLoading ? (
                <EmptyState bordered={false}>Loading the chat...</EmptyState>
              ) : transcript.isError ? (
                <Alert variant="error">{getErrorMessage(transcript.error, "The chat could not be loaded.")}</Alert>
              ) : t && t.messages.length === 0 ? (
                <EmptyState bordered={false}>This chat has no messages.</EmptyState>
              ) : (
                t?.messages.map((m, i) => {
                  const newSession = i > 0 && t.messages[i - 1].session_id !== m.session_id;
                  return (
                    <div key={`${m.session_id}-${i}`}>
                      {newSession && <p className="my-2 text-center text-2xs text-ink-subtle">New session</p>}
                      <div className={cn("flex flex-col gap-1", m.role === "user" ? "items-end" : "items-start")}>
                        <div
                          className={cn(
                            "max-w-[85%] rounded-lg px-3 py-2 text-sm whitespace-pre-wrap",
                            m.role === "user" ? "bg-accent text-accent-foreground" : "border border-border bg-card text-ink-body"
                          )}
                        >
                          {m.content}
                        </div>
                        <span className="text-2xs text-ink-subtle">
                          {m.role === "user" ? chat.student_name : "AI tutor"} · {formatDateTime(m.created_at)}
                          {m.interrupted && " · Reply cut off"}
                          {m.role === "user" && ` · ICAP: ${m.icap_level ?? "not classified"}`}
                        </span>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
            <div className="flex justify-end">
              <Button variant="secondary" onClick={() => onOpenChange(false)}>Close</Button>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
