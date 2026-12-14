"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, RotateCcw, Search } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { TaskChatActions, TaskStatusChip } from "@/components/tasks/TaskChatActions";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import { Tabs, TabsContent, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { formatDay } from "@/lib/catalog";
import { myChatRows } from "@/lib/studentChats";
import { chatService } from "@/services/chat.service";
import { classService } from "@/services/class.service";
import { taskService } from "@/services/task.service";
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

function TasksTab({ tasks }: { tasks: Task[] }) {
  const pager = usePager(tasks.length);
  return (
    <div className="flex flex-col gap-2.5 pt-1">
      <p className="text-muted-foreground">
        Tasks from your teacher, newest first. Open a task to chat with the AI tutor, and mark it complete when you are done.
      </p>
      {tasks.length === 0 ? (
        <EmptyState>Your teacher has not added any tasks yet.</EmptyState>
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
              <TaskChatActions task={t} />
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
          <div className="grid grid-cols-[minmax(200px,2fr)_150px_110px] items-center gap-2.5 border-b border-border bg-background px-4 py-2.5 font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">
            <span>Task</span><span>Last active</span><span />
          </div>
          {sessions.isLoading ? (
            <p className="px-4 py-7 text-center text-muted-foreground">Loading your chats...</p>
          ) : rows.length === 0 ? (
            <p className="px-4 py-7 text-center text-muted-foreground">
              {query ? "No chats match your search." : "You have not started a chat in this class yet."}
            </p>
          ) : (
            pager.slice(rows).map((r) => (
              <div key={r.id} className="grid grid-cols-[minmax(200px,2fr)_150px_110px] items-center gap-2.5 border-b border-border px-4 py-[11px] last:border-b-0">
                <span className="min-w-0 font-semibold wrap-anywhere">{r.task}</span>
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

// A student's class page from the Student-ClassDetail design (PRD S-4..S-8).
// The Materials tab waits for a student materials API (S-7, WP-9).
export function StudentClassDetailScreen({ classId }: { classId: string }) {
  const klass = useQuery({ queryKey: ["class", classId], queryFn: () => classService.getClassDetail(classId) });
  const tasks = useQuery({ queryKey: ["tasksByClass", classId], queryFn: () => taskService.getTasksByClass(classId) });
  const sessions = useQuery({ queryKey: ["mySessions"], queryFn: chatService.getMySessions });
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
                <TabsTrigger value="chats">My chats <TabsCount>{chatCount}</TabsCount></TabsTrigger>
              </TabsList>
              <TabsContent value="tasks"><TasksTab tasks={sorted} /></TabsContent>
              <TabsContent value="chats"><ChatsTab tasks={sorted} /></TabsContent>
            </Tabs>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
