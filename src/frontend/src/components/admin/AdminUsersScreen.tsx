"use client";

import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Search } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { CreateUserDialog } from "@/components/admin/CreateUserDialog";
import { CsvImportDialog } from "@/components/admin/CsvImportDialog";
import { TemporaryPasswordDialog } from "@/components/admin/TemporaryPasswordDialog";
import { UserActionMenu, useUserActionFlow } from "@/components/admin/UserActions";
import { MustChangeTag, RolePill, UserStatusBadge } from "@/components/admin/UserStatusBadge";
import { Alert } from "@/components/ui/alert";
import { CountBadge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { classesLabel, isPersonalEmail, requestedLabel, whenLabel } from "@/lib/adminUsers";
import { cn } from "@/lib/utils";
import { adminService } from "@/services/admin.service";
import type { AdminUserRow, UserWithPassword } from "@/types/admin.types";
import type { UserRole, UserStatus } from "@/types/auth.types";

type View = "all" | "pending";
type RoleFilter = UserRole | "all";
// "All users" holds every account that has been decided on; pending ones
// have their own tab (PRD AS-2), so they are never in this filter.
type StatusFilter = Exclude<UserStatus, "pending"> | "any";

const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: "any", label: "All statuses" },
  { value: "active", label: "Active" },
  { value: "suspended", label: "Deactivated" },
  { value: "rejected", label: "Rejected" },
];

// The Actions column stays pinned to the right edge of the table's scroll
// area, so Manage and the row menu are reachable at any width. Pinned cells
// need an opaque background, or the scrolled columns show through.
const PINNED = "sticky right-0 border-l border-border";

function isStatusFilter(v: string | null): v is StatusFilter {
  return STATUS_FILTERS.some((s) => s.value === v);
}

function useDebounced<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return debounced;
}

function Initial({ name, className }: { name: string; className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "flex size-[30px] shrink-0 items-center justify-center rounded-full bg-accent text-sm font-bold text-accent-foreground",
        className
      )}
    >
      {name.charAt(0).toUpperCase()}
    </div>
  );
}

function Chips<T extends string>({ label, value, options, onChange }: {
  label: string;
  value: T;
  options: { value: T; label: string; count: number }[];
  onChange: (v: T) => void;
}) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => onChange(o.value)}
            className={cn(
              "h-8 rounded-full border px-3 text-sm font-semibold transition-colors",
              on
                ? "border-primary bg-primary text-primary-foreground"
                : "border-input bg-card text-ink-body hover:bg-background"
            )}
          >
            {o.label} <span className="tabular-nums">{o.count}</span>
          </button>
        );
      })}
    </div>
  );
}

// The status comes in as a prop from the server page rather than from
// useSearchParams: that would need a Suspense boundary, which hydrates after
// the sidebar and could render counts the server HTML did not have.
// `?status=pending` opens Waiting for approval; any other status opens All
// users filtered to it.
export function AdminUsersScreen({ initialStatus }: { initialStatus: string | null }) {
  const router = useRouter();
  const { user: me, allowed } = useRequireAdmin();

  const [view, setView] = useState<View>(initialStatus === "pending" ? "pending" : "all");
  const [status, setStatus] = useState<StatusFilter>(isStatusFilter(initialStatus) ? initialStatus : "any");
  const [role, setRole] = useState<RoleFilter>("all");
  const [search, setSearch] = useState("");
  const q = useDebounced(search.trim(), 250);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [creating, setCreating] = useState(false);
  const [importing, setImporting] = useState(false);
  const [created, setCreated] = useState<UserWithPassword | null>(null);
  const flow = useUserActionFlow();

  // One list for both tabs: the counts on the tabs and the chips come from
  // the same rows the table shows, so they can never disagree.
  const { data: users, isLoading, isError } = useQuery({
    queryKey: ["adminUsers", { q }],
    queryFn: () => adminService.listUsers({ q: q || undefined }),
    enabled: allowed,
  });

  const all = users ?? [];
  const decided = all.filter((u) => u.status !== "pending");
  const pending = all.filter((u) => u.status === "pending");
  const inView = view === "pending" ? pending : decided.filter((u) => status === "any" || u.status === status);
  const byRole = (r: UserRole) => inView.filter((u) => u.role === r).length;
  const shown = role === "all" ? inView : inView.filter((u) => u.role === role);
  const rows = shown.slice((page - 1) * pageSize, page * pageSize);

  const changeView = (next: View) => {
    setView(next);
    setRole("all");
    setPage(1);
    router.replace(next === "pending" ? "/admin/users?status=pending" : "/admin/users", { scroll: false });
  };

  const roleOptions: { value: RoleFilter; label: string; count: number }[] =
    view === "pending"
      ? [
          { value: "all", label: "All", count: inView.length },
          { value: "teacher", label: "Teachers", count: byRole("teacher") },
          { value: "student", label: "Students", count: byRole("student") },
        ]
      : [
          { value: "all", label: "All", count: inView.length },
          { value: "teacher", label: "Teachers", count: byRole("teacher") },
          { value: "student", label: "Students", count: byRole("student") },
          { value: "admin", label: "Admins", count: byRole("admin") },
        ];

  const filtered = q !== "" || role !== "all" || (view === "all" && status !== "any");

  return (
    <DashboardLayout title="Users">
      <div className="space-y-4">
        <header className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="type-page-title text-[26px]">Users</h2>
            <p className="text-muted-foreground">
              Approve registrations, add accounts and manage everyone in one place.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setImporting(true)}>Import from CSV</Button>
            <Button onClick={() => setCreating(true)}>Add user</Button>
          </div>
        </header>

        <div role="group" aria-label="View" className="flex gap-1 border-b border-border">
          {([
            ["all", "All users", decided.length],
            ["pending", "Waiting for approval", pending.length],
          ] as const).map(([value, label, count]) => {
            const on = view === value;
            return (
              <button
                key={value}
                type="button"
                aria-pressed={on}
                onClick={() => changeView(value)}
                className={cn(
                  "-mb-px flex h-[34px] items-center gap-1.5 border-b-[3px] px-3.5 text-sm font-semibold",
                  on ? "border-primary text-accent-foreground" : "border-transparent text-ink-subtle hover:text-foreground"
                )}
              >
                {label}
                {users &&
                  (value === "pending" ? (
                    <CountBadge variant="solid">{count}</CountBadge>
                  ) : (
                    <span className="font-medium text-muted-foreground tabular-nums">{count}</span>
                  ))}
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-[220px] flex-[1_1_280px]">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              aria-label="Search users"
              placeholder="Search by name, email or ID"
              className="pl-9"
              value={search}
              onChange={(e) => { setSearch(e.target.value); setPage(1); }}
            />
          </div>
          <Chips
            label="Filter by role"
            value={role}
            options={roleOptions}
            onChange={(v) => { setRole(v); setPage(1); }}
          />
          {view === "all" && (
            <Select value={status} onValueChange={(v) => { setStatus(v as StatusFilter); setPage(1); }}>
              <SelectTrigger aria-label="Status" className="w-[150px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {STATUS_FILTERS.map((s) => (
                  <SelectItem key={s.value} value={s.value}>{s.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </div>

        {flow.error && <Alert variant="error">{flow.error}</Alert>}

        {isLoading || !allowed ? (
          <EmptyState>Loading users...</EmptyState>
        ) : isError ? (
          <Alert variant="error">Users could not be loaded. Please try again.</Alert>
        ) : rows.length === 0 ? (
          view === "pending" && !filtered ? (
            <div className="flex flex-col items-center gap-1 rounded-lg border border-border bg-card px-4 py-8 text-center">
              <span className="font-display text-base font-semibold">Nothing waiting for approval</span>
              <span className="text-sm text-muted-foreground">New teacher and student requests will appear here.</span>
            </div>
          ) : (
            <EmptyState>{filtered ? "No users match these filters." : "No users here yet."}</EmptyState>
          )
        ) : view === "pending" ? (
          <ul aria-label="Waiting for approval" className="flex flex-col rounded-lg border border-border bg-card">
            {rows.map((u) => (
              <li key={u.id} className="flex flex-wrap items-center gap-3 border-b border-border px-[18px] py-2.5 last:border-b-0">
                <Initial name={u.full_name} className="size-8" />
                <div className="flex min-w-0 flex-[2_1_220px] flex-col gap-0.5">
                  <span className="font-semibold">{u.full_name}</span>
                  <span className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{u.email}</span>
                </div>
                <div className="flex min-w-0 flex-[1_1_120px] flex-col items-start gap-1">
                  <RolePill role={u.role} />
                  {isPersonalEmail(u.email) && (
                    <span className="text-2xs font-semibold text-warning">Personal email, verify the ID</span>
                  )}
                </div>
                <div className="flex min-w-0 flex-[2_1_180px] flex-col gap-0.5">
                  <span className="text-sm">{u.id_number ? `ID ${u.id_number}` : "No ID"}</span>
                  <span className="text-xs text-muted-foreground">{requestedLabel(u.created_at)}</span>
                </div>
                <div className="flex items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={flow.busyId === u.id}
                    onClick={() => flow.run(u, "reject")}
                    aria-label={`Reject ${u.full_name}`}
                  >
                    Reject
                  </Button>
                  <Button
                    size="sm"
                    disabled={flow.busyId === u.id}
                    onClick={() => flow.run(u, "approve")}
                    aria-label={`Approve ${u.full_name}`}
                  >
                    Approve
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        ) : (
          <UsersTable rows={rows} meId={me?.id} busyId={flow.busyId} onAction={flow.run} />
        )}

        {rows.length > 0 && (
          <Pagination
            page={page}
            pageSize={pageSize}
            total={shown.length}
            onPageChange={setPage}
            onPageSizeChange={(size) => { setPageSize(size); setPage(1); }}
            pageSizeOptions={[10, 20, 50]}
          />
        )}

        {flow.dialogs}
        <CreateUserDialog open={creating} onOpenChange={setCreating} onCreated={setCreated} />
        <CsvImportDialog open={importing} onOpenChange={setImporting} />
        <TemporaryPasswordDialog result={created} reason="created" onClose={() => setCreated(null)} />
      </div>
    </DashboardLayout>
  );
}

function UsersTable({ rows, meId, busyId, onAction }: {
  rows: AdminUserRow[];
  meId: string | undefined;
  busyId: string | null;
  onAction: ReturnType<typeof useUserActionFlow>["run"];
}) {
  return (
    <Table containerClassName="max-h-[560px]">
      <TableHeader>
        <TableRow>
          <TableHead>User</TableHead>
          <TableHead>Role</TableHead>
          <TableHead>Classes</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>Last active</TableHead>
          <TableHead className={`${PINNED} z-[2] text-right`}>
            <span className="sr-only">Actions</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((u) => (
          <TableRow key={u.id} className="group">
            <TableCell>
              {/* Capped so a long email cannot widen the table. */}
              <div className="flex max-w-[280px] items-center gap-2">
                <Initial name={u.full_name} />
                <div className="flex min-w-0 flex-col gap-0.5">
                  <span className="truncate font-semibold text-foreground">{u.full_name}</span>
                  <span className="truncate text-xs text-muted-foreground" title={u.email}>
                    {u.id_number ?? "No ID"} · {u.email}
                  </span>
                </div>
              </div>
            </TableCell>
            <TableCell><RolePill role={u.role} /></TableCell>
            {/* Capped: a student's class list is unbounded. */}
            <TableCell className="max-w-[160px] truncate" title={classesLabel(u)}>
              {classesLabel(u)}
            </TableCell>
            <TableCell>
              <div className="flex flex-wrap items-center gap-1">
                <UserStatusBadge status={u.status} />
                {u.must_change_password && u.status === "active" && <MustChangeTag />}
              </div>
            </TableCell>
            <TableCell className="whitespace-nowrap text-muted-foreground">
              {u.last_active ? whenLabel(u.last_active) : "No chat activity"}
            </TableCell>
            <TableCell className={`${PINNED} bg-card text-right group-hover:bg-background`}>
              <div className="flex items-center justify-end gap-2">
                <Link
                  href={`/admin/users/${u.id}`}
                  className="font-semibold whitespace-nowrap text-primary underline"
                >
                  Manage
                </Link>
                <UserActionMenu user={u} currentUserId={meId} busy={busyId === u.id} onAction={onAction} />
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
