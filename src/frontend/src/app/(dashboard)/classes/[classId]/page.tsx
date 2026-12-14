"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { managesClasses } from "@/lib/roles";
import { classService } from "@/services/class.service";
import { taskService } from "@/services/task.service";
import { Button } from "@/components/ui/button";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { formatDay } from "@/lib/catalog";
import { ArrowLeft, ClipboardList, Plus } from "lucide-react";
import { instructionsText } from "@/lib/richText";
import { StudentClassDetailScreen } from "@/components/classes/StudentClassDetailScreen";

// Students get their class page (PRD S-4..S-8); teachers keep this view
// until WP-8 brings the Teacher-ClassDetail design.
export default function ClassDetailPage() {
  const { classId } = useParams<{ classId: string }>();
  const { user } = useCurrentUser();
  if (!user) {
    return (
      <DashboardLayout title="Class">
        <p className="text-sm text-muted-foreground">Loading...</p>
      </DashboardLayout>
    );
  }
  if (!managesClasses(user)) return <StudentClassDetailScreen classId={classId} />;
  return <TeacherClassDetail classId={classId} />;
}

function TeacherClassDetail({ classId }: { classId: string }) {
  const router = useRouter();

  const { data: cls, isLoading: loadingClass } = useQuery({
    queryKey: ["class", classId],
    queryFn: () => classService.getClassDetail(classId),
  });

  const { data: tasks, isLoading: loadingTasks } = useQuery({
    queryKey: ["tasksByClass", classId],
    queryFn: () => taskService.getTasksByClass(classId),
  });

  const isLoading = loadingClass || loadingTasks;

  return (
    <DashboardLayout title={cls?.name ?? "Class Detail"}>
      <div className="max-w-2xl space-y-6">

        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.push("/classes")}
          className="text-muted-foreground -ml-2"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to classes
        </Button>

        {isLoading ? (
          <p className="text-muted-foreground text-sm">Loading...</p>
        ) : (
          <>
            {/* Class info */}
            <div className="space-y-1">
              <div className="flex items-center gap-3">
                <h2 className="text-2xl font-semibold">{cls?.name}</h2>
                {cls && <ClassStateBadge state={cls.state} />}
              </div>
              {cls?.description && (
                <p className="text-muted-foreground text-sm">{cls.description}</p>
              )}
              {cls && (
                <p className="text-xs text-muted-foreground">
                  {formatDay(cls.start_date)} to {formatDay(cls.end_date)}
                  <span className="font-mono"> · ID {cls.code}</span>
                </p>
              )}
            </div>

            <div className="flex gap-2">
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => router.push(`/classes/${classId}/edit`)}
                >
                  Edit class
                </Button>
                <Button
                  size="sm"
                  onClick={() => router.push(`/tasks/create?class_id=${classId}`)}
                >
                  <Plus className="w-4 h-4" />
                  Add task
                </Button>
            </div>

            {/* Tasks */}
            <div className="space-y-3">
              <h3 className="font-medium">Tasks</h3>

              {!tasks?.length ? (
                <div className="flex flex-col items-center justify-center py-12 text-center border rounded-lg">
                  <ClipboardList className="w-8 h-8 text-muted-foreground mb-2" />
                  <p className="text-sm font-medium">No tasks yet</p>
                </div>
              ) : (
                <div className="space-y-2">
                  {tasks.map((task) => (
                    <div
                      key={task.id}
                      className="flex items-center justify-between border rounded-lg p-3 hover:bg-muted/50 cursor-pointer transition-colors"
                      onClick={() => router.push(`/tasks/${task.id}`)}
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <p className="text-sm font-medium">{task.title}</p>
                        </div>
                        {task.description && (
                          <p className="text-xs text-muted-foreground mt-0.5 line-clamp-1">
                            {instructionsText(task.description)}
                          </p>
                        )}
                        {task.due_date && (
                          <p className="text-xs text-muted-foreground mt-0.5">
                            Due {new Date(task.due_date).toLocaleDateString()}
                          </p>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

          </>
        )}
      </div>
    </DashboardLayout>
  );
}