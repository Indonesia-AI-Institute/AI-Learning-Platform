"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Download, RotateCcw, Search } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { TaskChatActions, TaskStatusChip } from "@/components/tasks/TaskChatActions";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { MATERIAL_BADGE, fileType, formatBytes, formatDate, formatDay, includesTerm } from "@/lib/catalog";
import { getErrorMessage, isForbidden } from "@/lib/errors";
import { NoAccess } from "@/components/layout/NoAccess";
import { cn } from "@/lib/utils";
import { myChatRows } from "@/lib/studentChats";
import { chatService } from "@/services/chat.service";
import { classService } from "@/services/class.service";
import { taskService } from "@/services/task.service";
import type { ClassMaterial } from "@/types/catalog.types";
import type { Task } from "@/types/task.types";

const SIZES = [5, 10, 20];

function usePager(total: number) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(5);
  return {
    slice: <T,>(items: T[]) => items.slice((page - 1) * pageSize, page * pageSize),
    reset: () => setPage(1),
    props: {
      page, pageSize, total, onPageChange: setPage, pageSizeOptions: SIZES,
      onPageSizeChange: (n: number) => { setPageSize(n); setPage(1); },
    },
  };
}

function TasksTab({ tasks, opensOn }: { tasks: Task[]; opensOn: string | null }) {
  const pager = usePager(tasks.length);
  return (
    <div className="flex flex-col gap-2.5 pt-1">
      <p className="text-muted-foreground">
        Tasks from your teacher, newest first. Open a task to chat with the AI tutor, and mark it complete when you are done.
      </p>
      {tasks.length === 0 ? (
        <EmptyState>Your teacher has not added tasks yet.</EmptyState>
      ) : (
        <>
          {pager.slice(tasks).map((t) => (
            <article key={t.id} aria-label={t.title} className="flex flex-wrap items-center gap-4 rounded-lg border border-border bg-card px-4 py-3.5">
              <div className="flex min-w-0 flex-[1_1_240px] flex-wrap items-center gap-2">
                <h3 className="font-display text-[15px] font-semibold">
                  <Link href={`/tasks/${t.id}`} className="hover:text-primary">{t.title}</Link>
                </h3>
                <TaskStatusChip task={t} />
              </div>
              <TaskChatActions task={t} opensOn={opensOn} />
            </article>
          ))}
          <Pagination {...pager.props} noun="tasks" />
        </>
      )}
    </div>
  );
}

function ChatsTab({ tasks }: { tasks: Task[] }) {
  const [draft, setDraft] = useState("");
  const [query, setQuery] = useState("");
  const sessions = useQuery({ queryKey: ["mySessions"], queryFn: chatService.getMySessions });
  const rows = myChatRows(sessions.data ?? [], tasks, query);
  const pager = usePager(rows.length);
  const run = (term: string) => { setQuery(term); pager.reset(); };

  return (
    <div className="flex flex-col gap-2.5 pt-1">
      <form role="search" className="flex flex-wrap items-center gap-2" onSubmit={(e) => { e.preventDefault(); run(draft); }}>
        <Input
          type="search"
          aria-label="Search chats"
          placeholder="Search by task name"
          className="min-w-0 flex-[1_1_240px]"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <Button type="submit"><Search />Search</Button>
        <Button type="button" variant="secondary" onClick={() => { setDraft(""); run(""); }}><RotateCcw />Reset</Button>
      </form>
      {sessions.isError ? (
        <Alert variant="error">Your chats could not be loaded. Please try again.</Alert>
      ) : (
        <div className="overflow-hidden rounded-lg border border-border bg-card">
          <div className="grid grid-cols-[minmax(200px,2fr)_80px_150px_110px] items-center gap-2.5 border-b border-border bg-background px-4 py-2.5 font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">
            <span>Task</span><span>Prompts</span><span>Last active</span><span />
          </div>
          {sessions.isLoading ? (
            <p className="px-4 py-7 text-center text-muted-foreground">Loading your chats...</p>
          ) : rows.length === 0 ? (
            <p className="px-4 py-7 text-center text-muted-foreground">
              {query ? "No chats match your search." : "You have not started a chat in this class yet."}
            </p>
          ) : (
            pager.slice(rows).map((r) => (
              <div key={r.id} className="grid grid-cols-[minmax(200px,2fr)_80px_150px_110px] items-center gap-2.5 border-b border-border px-4 py-[11px] last:border-b-0">
                <span className="min-w-0 font-semibold wrap-anywhere">{r.task}</span>
                <span className="font-mono text-ink-body">{r.prompts}</span>
                <span className="text-ink-body">{r.lastActive}</span>
                <Button asChild variant="secondary" size="sm" className="justify-self-end">
                  <Link href={`/chat/${r.id}`} aria-label={`View chat for ${r.task}`}>View chat</Link>
                </Button>
              </div>
            ))
          )}
        </div>
      )}
      {rows.length > 0 && <Pagination {...pager.props} noun="chats" />}
    </div>
  );
}

// PRD S-7, SS-5: the class's files, read-only, searchable by file name,
// paginated; Download saves the original file.
function MaterialsTab({ materials, isLoading, isError }: {
  materials: ClassMaterial[] | undefined; isLoading: boolean; isError: boolean;
}) {
  const [draft, setDraft] = useState("");
  const [query, setQuery] = useState("");
  const [downloadError, setDownloadError] = useState<unknown>(null);
  const rows = (materials ?? []).filter((m) => includesTerm(query, m.file_name));
  const pager = usePager(rows.length);
  const run = (term: string) => { setQuery(term); pager.reset(); };

  const download = async (m: ClassMaterial) => {
    setDownloadError(null);
    try {
      const url = URL.createObjectURL(await classService.downloadMaterial(m.id));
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
    <div className="flex flex-col gap-2.5 pt-1">
      <form role="search" className="flex flex-wrap items-center gap-2" onSubmit={(e) => { e.preventDefault(); run(draft); }}>
        <Input
          type="search"
          aria-label="Search files"
          placeholder="Search by file name"
          className="min-w-0 flex-[1_1_240px]"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <Button type="submit"><Search />Search</Button>
        <Button type="button" variant="secondary" onClick={() => { setDraft(""); run(""); }}><RotateCcw />Reset</Button>
      </form>
      <p className="text-sm text-muted-foreground">Files from your teacher for this class. Download them to read or study.</p>
      {downloadError ? <Alert variant="error">{getErrorMessage(downloadError, "The file could not be downloaded.")}</Alert> : null}
      {isLoading ? (
        <EmptyState>Loading files...</EmptyState>
      ) : isError ? (
        <Alert variant="error">The files could not be loaded. Please try again.</Alert>
      ) : rows.length === 0 ? (
        <EmptyState>
          {query ? (
            <span className="flex flex-col items-center gap-2">
              No files match your search.
              <Button variant="secondary" size="sm" onClick={() => { setDraft(""); run(""); }}>Reset</Button>
            </span>
          ) : "No files yet."}
        </EmptyState>
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[60px]">Type</TableHead>
                <TableHead>File</TableHead>
                <TableHead className="w-[80px]">Size</TableHead>
                <TableHead>Added by</TableHead>
                <TableHead className="w-[110px]">Added</TableHead>
                <TableHead className="w-[60px]"><span className="sr-only">Download</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {pager.slice(rows).map((m) => {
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
                      <div className="flex justify-end">
                        <Button variant="secondary" size="icon-sm" aria-label={`Download ${m.file_name}`} title="Download file" onClick={() => download(m)}>
                          <Download />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          <Pagination {...pager.props} noun="files" />
        </>
      )}
    </div>
  );
}

// A student's class page from the Student-ClassDetail design (PRD S-4..S-8).
export function StudentClassDetailScreen({ classId }: { classId: string }) {
  const klass = useQuery({ queryKey: ["class", classId], queryFn: () => classService.getClassDetail(classId) });
  const tasks = useQuery({ queryKey: ["tasksByClass", classId], queryFn: () => taskService.getTasksByClass(classId) });
  const sessions = useQuery({ queryKey: ["mySessions"], queryFn: chatService.getMySessions });
  const materials = useQuery({ queryKey: ["classMaterials", classId], queryFn: () => classService.listMaterials(classId) });
  const k = klass.data;
  // S-4: newest first.
  const sorted = [...(tasks.data ?? [])].sort((a, b) => (b.created_at ?? "").localeCompare(a.created_at ?? ""));
  const chatCount = myChatRows(sessions.data ?? [], sorted, "").length;

  return (
    <DashboardLayout title={k?.name ?? "Class"}>
      <div className="flex flex-col gap-3">
        <Link href="/classes" className="inline-flex items-center gap-[5px] self-start font-semibold text-nav hover:text-primary">
          <ArrowLeft className="size-4" />All classes
        </Link>

        {klass.isLoading || tasks.isLoading ? (
          <EmptyState>Loading the class...</EmptyState>
        ) : isForbidden(klass.error) || isForbidden(tasks.error) ? (
          <NoAccess />
        ) : klass.isError || tasks.isError || !k ? (
          <Alert variant="error">This class could not be loaded. Please try again.</Alert>
        ) : (
          <>
            <header className="flex flex-col gap-1.5">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="type-page-title">{k.name}</h2>
                <span className="font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">ID {k.code}</span>
                <ClassStateBadge state={k.state} />
              </div>
              <p className="max-w-[820px] leading-normal text-muted-foreground">
                {k.description && `${k.description} `}
                {k.owner && <>Taught by <strong className="font-semibold text-foreground">{k.owner.full_name}</strong>. </>}
                {formatDay(k.start_date)} to {formatDay(k.end_date)}.
              </p>
            </header>

            <Tabs defaultValue="tasks">
              <TabsList aria-label="Class sections">
                <TabsTrigger value="tasks">Tasks <TabsCount>{sorted.length}</TabsCount></TabsTrigger>
                <TabsTrigger value="materials">Materials <TabsCount>{materials.data?.length ?? 0}</TabsCount></TabsTrigger>
                <TabsTrigger value="chats">My chats <TabsCount>{chatCount}</TabsCount></TabsTrigger>
              </TabsList>
              <TabsContent value="tasks"><TasksTab tasks={sorted} opensOn={k.state === "upcoming" ? k.start_date : null} /></TabsContent>
              <TabsContent value="materials">
                <MaterialsTab materials={materials.data} isLoading={materials.isLoading} isError={materials.isError} />
              </TabsContent>
              <TabsContent value="chats"><ChatsTab tasks={sorted} /></TabsContent>
            </Tabs>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
