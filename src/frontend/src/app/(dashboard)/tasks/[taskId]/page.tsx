"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { managesClasses } from "@/lib/roles";
import { taskService } from "@/services/task.service";
import { Button } from "@/components/ui/button";
import { ArrowLeft, Calendar, Users } from "lucide-react";
import { cn } from "@/lib/utils";
import { RichText } from "@/components/tasks/RichText";
import { TaskChatActions, TaskStatusChip } from "@/components/tasks/TaskChatActions";

export default function TaskDetailPage() {
  const { taskId } = useParams<{ taskId: string }>();
  const router = useRouter();
  const { user } = useCurrentUser();
  const isTeacher = managesClasses(user);

  const { data: task, isLoading: loadingTask } = useQuery({
    queryKey: ["task", taskId],
    queryFn: () => taskService.getTaskDetail(taskId),
  });

  return (
    <DashboardLayout title={task?.title ?? "Task Detail"}>
      <div className="max-w-2xl space-y-6">

        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.back()}
          className="text-muted-foreground -ml-2"
        >
          <ArrowLeft className="w-4 h-4" />
          Back
        </Button>

        {loadingTask ? (
          <div className="flex items-center gap-2 py-8">
            <div className="w-5 h-5 border-2 border-primary border-t-transparent rounded-full animate-spin" />
            <p className="text-muted-foreground text-sm">Loading...</p>
          </div>
        ) : (
          <>
            <div className="space-y-3">
              <div className="flex items-start gap-3 flex-wrap">
                <h2 className="text-2xl font-semibold">{task?.title}</h2>
                {!isTeacher && task && <span className="mt-1.5"><TaskStatusChip task={task} /></span>}
              </div>

              <div className="flex flex-wrap gap-2">
                {task?.class_info && (
                  <button
                    onClick={() => router.push(`/classes/${task.class_info!.id}`)}
                    className="inline-flex items-center gap-1.5 text-xs text-muted-foreground bg-muted px-2.5 py-1 rounded-full hover:bg-muted/80 transition-colors"
                  >
                    <Users className="w-3 h-3" />
                    {task.class_info.name}
                  </button>
                )}
                {task?.due_date && (
                  <div className={cn(
                    "inline-flex items-center gap-1.5 text-xs px-2.5 py-1 rounded-full",
                    task.ended ? "bg-destructive-soft text-destructive" : "bg-muted text-muted-foreground"
                  )}>
                    <Calendar className="w-3 h-3" />
                    {task.ended ? "Ended" : "Due"}{" "}
                    {new Date(task.due_date).toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" })}
                  </div>
                )}
              </div>

              {/* PRD S-10: the full instructions, images with their captions. */}
              <RichText html={task?.description} />
            </div>

            {/* S-5: the student's one chat on this task. */}
            {!isTeacher && task && (
              <div className="flex items-center justify-between gap-4 rounded-lg border p-4">
                <div>
                  <p className="text-sm font-medium">Your chat with the tutor</p>
                  <p className="text-xs text-muted-foreground mt-0.5">
                    {task.my_status === "completed"
                      ? "This task is completed. Your chat stays readable."
                      : "One chat per task; it keeps your whole conversation."}
                  </p>
                </div>
                <TaskChatActions task={task} />
              </div>
            )}

            {/* Tasks are edited on the class detail's Tasks tab (D-030 Q-4). */}
            {isTeacher && task?.class_info && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => router.push(`/classes/${task.class_info!.id}`)}
              >
                Edit in class
              </Button>
            )}
          </>
        )}
      </div>
    </DashboardLayout>
  );
}