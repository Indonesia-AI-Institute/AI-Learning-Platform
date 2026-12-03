"use client";

import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Plus, Search, Upload } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { CreateUserDialog } from "@/components/admin/CreateUserDialog";
import { CsvImportDialog } from "@/components/admin/CsvImportDialog";
import { TemporaryPasswordDialog } from "@/components/admin/TemporaryPasswordDialog";
import { UserActionMenu, useUserActionFlow } from "@/components/admin/UserActions";
import { UserStatusBadge } from "@/components/admin/UserStatusBadge";
import { Alert } from "@/components/ui/alert";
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
import { Tabs, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { adminService } from "@/services/admin.service";
import type { AdminUserRow, UserWithPassword } from "@/types/admin.types";
import type { UserRole, UserStatus } from "@/types/auth.types";

type StatusTab = UserStatus | "all";
type RoleFilter = UserRole | "all";

const TABS: { value: StatusTab; label: string }[] = [
  { value: "pending", label: "Waiting for approval" },
  { value: "active", label: "Active" },
  { value: "suspended", label: "Suspended" },
  { value: "rejected", label: "Rejected" },
  { value: "all", label: "All" },
];

const ROLE_LABEL: Record<UserRole, string> = { student: "Student", teacher: "Teacher", admin: "Admin" };

// The API sends structured values, not a formatted string, so the wording
// lives here. An admin reaches every class by role, not by a stored list;
// class_names is unbounded, so only the first two are shown.
function classesLabel(u: AdminUserRow): string {
  if (u.role === "admin") return "All classes";
  if (u.role === "teacher") {
    return u.class_count > 0 ? `${u.class_count} ${u.class_count === 1 ? "class" : "classes"}` : "—";
  }
  const [first, second, ...rest] = u.class_names;
  if (!first) return "—";
  const shown = second ? `${first}, ${second}` : first;
  return rest.length > 0 ? `${shown} +${rest.length}` : shown;
}

// The Actions column stays pinned to the right edge of the table's scroll
// area, so Manage and the row menu are reachable at any width; the other
// columns scroll beneath it when the table is wider than its container
// (narrow screens, or the sidebar expanded at 1024px). Pinned cells need an
// opaque background, or the scrolled columns show through.
const PINNED = "sticky right-0 border-l border-border";

function isStatusTab(v: string | null): v is StatusTab {
  return TABS.some((t) => t.value === v);
}

function useDebounced<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return debounced;
}

// The status tab comes in as a prop from the server page rather than from
// useSearchParams: that would need a Suspense boundary, which hydrates after
// the sidebar, whose summary query can have finished by then and render tab
// counts the server HTML did not have.
export function AdminUsersScreen({ initialStatus }: { initialStatus: string | null }) {
  const router = useRouter();
  const { user: me, allowed } = useRequireAdmin();

  const [tab, setTab] = useState<StatusTab>(isStatusTab(initialStatus) ? initialStatus : "pending");
  const [role, setRole] = useState<RoleFilter>("all");
  const [search, setSearch] = useState("");
  const q = useDebounced(search.trim(), 250);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [creating, setCreating] = useState(false);
  const [importing, setImporting] = useState(false);
  const [created, setCreated] = useState<UserWithPassword | null>(null);
  const flow = useUserActionFlow();

  const filter = {
    status: tab === "all" ? undefined : tab,
    role: role === "all" ? undefined : role,
    q: q || undefined,
  };

  const { data: users, isLoading, isError } = useQuery({
    queryKey: ["adminUsers", filter],
    queryFn: () => adminService.listUsers(filter),
    enabled: allowed,
  });
  const { data: summary } = useQuery({
    queryKey: ["adminSummary"],
    queryFn: adminService.getSummary,
    enabled: allowed,
  });

  // Every filter change starts again from the first page.
  const changeTab = (value: string) => {
    if (!isStatusTab(value)) return;
    setTab(value);
    setPage(1);
    router.replace(`/admin/users?status=${value}`, { scroll: false });
  };

  const count = (t: StatusTab) =>
    summary && t !== "all" ? summary[t] : undefined;

  const rows = users?.slice((page - 1) * pageSize, page * pageSize) ?? [];

  return (
    <DashboardLayout title="Users">
      <div className="space-y-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="type-page-title">Users</h2>
            <p className="mt-1 text-muted-foreground">
              Approve registrations, add accounts and control who can sign in.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setImporting(true)}>
              <Upload />
              Import from CSV
            </Button>
            <Button onClick={() => setCreating(true)}>
              <Plus />
              Add user
            </Button>
          </div>
        </div>

        <Tabs value={tab} onValueChange={changeTab}>
          <TabsList aria-label="Account status">
            {TABS.map((t) => (
              <TabsTrigger key={t.value} value={t.value}>
                {t.label}
                {count(t.value) !== undefined && <TabsCount>{count(t.value)}</TabsCount>}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-[220px] flex-1 sm:max-w-sm">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              aria-label="Search users"
              placeholder="Search name, email or ID"
              className="pl-9"
              value={search}
              onChange={(e) => { setSearch(e.target.value); setPage(1); }}
            />
          </div>
          <Select value={role} onValueChange={(v) => { setRole(v as RoleFilter); setPage(1); }}>
            <SelectTrigger aria-label="Role" className="w-[150px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All roles</SelectItem>
              <SelectItem value="teacher">Teachers</SelectItem>
              <SelectItem value="student">Students</SelectItem>
              <SelectItem value="admin">Admins</SelectItem>
            </SelectContent>
          </Select>
        </div>

        {flow.error && (
          <Alert variant="error">{flow.error}</Alert>
        )}

        {isLoading || !allowed ? (
          <EmptyState>Loading users...</EmptyState>
        ) : isError ? (
          <Alert variant="error">Users could not be loaded. Please try again.</Alert>
        ) : rows.length === 0 ? (
          <EmptyState>
            {q || role !== "all"
              ? "No users match these filters."
              : tab === "pending"
                ? "No registrations are waiting for approval."
                : "No users here yet."}
          </EmptyState>
        ) : (
          <>
            <Table containerClassName="max-h-[560px]">
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Classes</TableHead>
                  <TableHead>School ID</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>{tab === "pending" ? "Requested" : "Joined"}</TableHead>
                  <TableHead>Last active</TableHead>
                  <TableHead className={`${PINNED} z-[2] text-right`}>Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((u) => (
                  <TableRow key={u.id} className="group">
                    <TableCell>
                      {/* Capped so a long email cannot widen the table — see
                          the Classes cell below. */}
                      <div className="flex max-w-[190px] flex-col">
                        <span className="truncate font-semibold text-foreground">{u.full_name}</span>
                        <span className="truncate text-xs text-muted-foreground" title={u.email}>
                          {u.email}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>{ROLE_LABEL[u.role]}</TableCell>
                    {/* Capped: a student's class list is unbounded (6 is already
                        real in dev data) and uncapped it pushed the Actions
                        column off-screen at every desktop width. */}
                    <TableCell className="max-w-[140px] truncate" title={classesLabel(u)}>
                      {classesLabel(u)}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{u.id_number ?? "—"}</TableCell>
                    <TableCell>
                      <div className="flex flex-col items-start gap-1">
                        <UserStatusBadge status={u.status} />
                        {u.must_change_password && u.status === "active" && (
                          <span className="text-2xs text-muted-foreground">Must set a new password</span>
                        )}
                      </div>
                    </TableCell>
                    <TableCell className="whitespace-nowrap">
                      {new Date(u.created_at).toLocaleDateString()}
                    </TableCell>
                    <TableCell>
                      {u.last_active ? (
                        <span className="whitespace-nowrap">{new Date(u.last_active).toLocaleDateString()}</span>
                      ) : (
                        <span className="text-muted-foreground">No chat activity</span>
                      )}
                    </TableCell>
                    <TableCell className={`${PINNED} bg-card text-right group-hover:bg-background`}>
                      <div className="flex items-center justify-end gap-2">
                        <Link
                          href={`/admin/users/${u.id}`}
                          className="font-semibold whitespace-nowrap text-primary underline"
                        >
                          Manage
                        </Link>
                        <UserActionMenu
                          user={u}
                          currentUserId={me?.id}
                          busy={flow.busyId === u.id}
                          onAction={flow.run}
                        />
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pagination
              page={page}
              pageSize={pageSize}
              total={users?.length ?? 0}
              onPageChange={setPage}
              onPageSizeChange={(size) => { setPageSize(size); setPage(1); }}
              pageSizeOptions={[10, 20, 50]}
            />
          </>
        )}

        {flow.dialogs}
        <CreateUserDialog open={creating} onOpenChange={setCreating} onCreated={setCreated} />
        <CsvImportDialog open={importing} onOpenChange={setImporting} />
        <TemporaryPasswordDialog result={created} reason="created" onClose={() => setCreated(null)} />
      </div>
    </DashboardLayout>
  );
}
