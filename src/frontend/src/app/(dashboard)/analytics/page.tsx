"use client";

import { RequireRole } from "@/components/layout/RequireRole";
import { managesClasses } from "@/lib/roles";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { classService } from "@/services/class.service";
import { taskService } from "@/services/task.service";
import { analyticsService } from "@/services/analytics.service";
import { StudentAnalyticsSummary } from "@/types/analytics.types";
import { formatDuration } from "@/components/dashboard/StudentDashboard";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { Alert } from "@/components/ui/alert";
import { BarChart2, ChevronRight, Search, Eye } from "lucide-react";

type FilterLevel = "class" | "task";

// Structural type covering just what the selector list actually reads —
// classes and tasks each satisfy this without needing to
// reconcile their full, unrelated shapes into one union.
type SelectableItem = { id: string; name?: string; title?: string };

// Per-student chat activity in a class or a task. The ICAP level of each
// chat is in the class's Chats tab (PRD T-12..T-14); the per-prompt
// categories this page used to show were retired (D-003, D-028 Q-2).
function ActivityTable({
  data,
  onViewStudent,
}: {
  data: StudentAnalyticsSummary[];
  onViewStudent: (studentId: string, name: string) => void;
}) {
  const [search, setSearch] = useState("");

  const filtered = useMemo(() => {
    if (!search) return data;
    const q = search.toLowerCase();
    return data.filter((row) => row.student_name.toLowerCase().includes(q));
  }, [data, search]);

  if (!data.length) return (
    <p className="text-sm text-muted-foreground py-8 text-center">No data yet.</p>
  );

  return (
    <div className="space-y-5">
      <div className="relative">
        <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
        <Input
          placeholder="Search by student name..."
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="pl-9"
        />
      </div>

      <div className="border rounded-lg overflow-x-auto">
        <table className="w-full text-xs">
          <thead className="bg-muted/50">
            <tr>
              <th className="text-left px-3 py-3 font-medium text-muted-foreground">Student</th>
              <th className="text-right px-3 py-3 font-medium text-muted-foreground">Chats</th>
              <th className="text-right px-3 py-3 font-medium text-muted-foreground">Prompts</th>
              <th className="text-right px-3 py-3 font-medium text-muted-foreground">Avg prompt length</th>
              <th className="text-right px-3 py-3 font-medium text-muted-foreground">Time</th>
              <th className="text-center px-3 py-3 font-medium text-muted-foreground">Chat</th>
            </tr>
          </thead>
          <tbody className="divide-y">
            {filtered.map((row) => (
              <tr key={row.student_id} className="hover:bg-muted/30">
                <td className="px-3 py-2.5 font-medium whitespace-nowrap">{row.student_name}</td>
                <td className="px-3 py-2.5 text-right">{row.total_sessions}</td>
                <td className="px-3 py-2.5 text-right font-medium">{row.total_prompts}</td>
                <td className="px-3 py-2.5 text-right">{Math.round(row.avg_prompt_length)}</td>
                <td className="px-3 py-2.5 text-right">{formatDuration(row.total_duration_seconds)}</td>
                <td className="px-3 py-2.5 text-center">
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 px-2"
                    aria-label={`View ${row.student_name}`}
                    onClick={() => onViewStudent(row.student_id, row.student_name)}
                  >
                    <Eye className="w-3.5 h-3.5" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function TeacherAnalyticsPage() {
  const router = useRouter();
  const [filterLevel, setFilterLevel] = useState<FilterLevel>("class");
  const [selectedClassId, setSelectedClassId] = useState<string | null>(null);
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null);
  const [selectorSearch, setSelectorSearch] = useState("");

  const { data: classes } = useQuery({
    queryKey: ["myClasses"],
    queryFn: () => classService.getMyClasses(),
  });

  const { data: tasks } = useQuery({
    queryKey: ["tasksByClass", selectedClassId],
    queryFn: () => taskService.getTasksByClass(selectedClassId!),
    enabled: filterLevel === "task" && !!selectedClassId,
  });

  const activeId = filterLevel === "class" ? selectedClassId : selectedTaskId;

  const { data: activity, isLoading } = useQuery({
    queryKey: ["activity", filterLevel, activeId],
    queryFn: async (): Promise<StudentAnalyticsSummary[]> => {
      if (!activeId) return [];
      if (filterLevel === "class") return analyticsService.getClassActivity(activeId);
      return analyticsService.getTaskActivity(activeId);
    },
    enabled: !!activeId,
  });

  const filteredItems = useMemo(() => {
    const allItems: SelectableItem[] = filterLevel === "class" ? (classes ?? []) : (tasks ?? []);
    if (!selectorSearch) return allItems;
    return allItems.filter((item) =>
      (item.name ?? item.title ?? "").toLowerCase().includes(selectorSearch.toLowerCase())
    );
  }, [filterLevel, classes, tasks, selectorSearch]);

  const getItemLabel = (item: SelectableItem) => item.name ?? item.title ?? item.id;

  const handleSelectItem = (id: string) => {
    if (filterLevel === "class") { setSelectedClassId(id); setSelectedTaskId(null); }
    else { setSelectedTaskId(id); }
  };

  const handleViewStudent = (studentId: string, name: string) => {
    router.push(`/analytics/student/${studentId}?name=${encodeURIComponent(name)}`);
  };

  const handleLevelChange = (level: FilterLevel) => {
    setFilterLevel(level);
    setSelectorSearch("");
    // Only reset the task pick — the class selection stays so switching
    // back to "task" doesn't lose which class it was scoped to.
    if (level !== "task") setSelectedTaskId(null);
  };

  return (
    <DashboardLayout title="Analytics">
      <div className="space-y-6">

        <div>
          <h2 className="text-2xl font-semibold">Analytics</h2>
          <p className="text-muted-foreground text-sm mt-1">
            Student chat activity per class or task
          </p>
        </div>

        {/* Filter level tabs */}
        <div className="flex gap-2 border-b pb-3">
          {(["class", "task"] as FilterLevel[]).map((level) => (
            <button
              key={level}
              onClick={() => handleLevelChange(level)}
              className={`px-4 py-1.5 rounded-md text-sm capitalize transition-colors ${
                filterLevel === level
                  ? "bg-primary text-primary-foreground"
                  : "border hover:bg-muted"
              }`}
            >
              By {level}
            </button>
          ))}
        </div>

        {/* Task filter note */}
        {filterLevel === "task" && !selectedClassId && (
          <Alert variant="warning">
            Select a class first from the <strong>By Class</strong> tab, then switch back to By Task to filter tasks.
          </Alert>
        )}

        <div className="grid grid-cols-1 lg:grid-cols-4 gap-6">

          {/* Selector */}
          <div className="space-y-3">
            <p className="text-sm font-medium text-muted-foreground capitalize">
              Select {filterLevel}
            </p>

            {/* Search selector */}
            <div className="relative">
              <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted-foreground" />
              <Input
                placeholder={`Search ${filterLevel}...`}
                value={selectorSearch}
                onChange={(e) => setSelectorSearch(e.target.value)}
                className="pl-8 h-8 text-sm"
              />
            </div>

            {!filteredItems.length ? (
              <p className="text-xs text-muted-foreground">
                {filterLevel === "task" && !selectedClassId
                  ? "Select a class first"
                  : filterLevel === "class" ? "No classes found" : "No tasks found"}
              </p>
            ) : (
              <div className="space-y-1.5 max-h-[400px] overflow-y-auto">
                {filteredItems.map((item) => (
                  <button
                    key={item.id}
                    onClick={() => handleSelectItem(item.id)}
                    className={`w-full text-left border rounded-lg p-2.5 text-sm transition-colors hover:bg-muted/50 ${
                      activeId === item.id ? "border-primary bg-primary/5" : ""
                    }`}
                  >
                    <div className="flex items-center justify-between">
                      <span className="font-medium truncate text-xs">{getItemLabel(item)}</span>
                      <ChevronRight className="w-3.5 h-3.5 text-muted-foreground shrink-0" />
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* Analytics panel */}
          <div className="lg:col-span-3">
            {!activeId ? (
              <div className="flex flex-col items-center justify-center py-16 text-center border rounded-lg h-full">
                <BarChart2 className="w-10 h-10 text-muted-foreground mb-3" />
                <p className="font-medium">Select a {filterLevel}</p>
                <p className="text-sm text-muted-foreground mt-1">
                  Choose from the list to view student activity
                </p>
              </div>
            ) : isLoading ? (
              <p className="text-muted-foreground text-sm">Loading...</p>
            ) : (
              <ActivityTable
                data={activity ?? []}
                onViewStudent={handleViewStudent}
              />
            )}
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}

// Another role gets the no-access page (WP-13b access sweep).
export default function Page() {
  return <RequireRole allow={managesClasses}><TeacherAnalyticsPage /></RequireRole>;
}
