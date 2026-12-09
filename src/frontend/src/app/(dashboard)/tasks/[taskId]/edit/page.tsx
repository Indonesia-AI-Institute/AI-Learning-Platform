"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { taskService } from "@/services/task.service";
import { Task } from "@/types/task.types";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ArrowLeft, AlertCircle } from "lucide-react";
import { TaskEditorForm, type TaskEditorValues } from "@/components/tasks/TaskEditorForm";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

// The same form as the admin's task dialog (D-009), on a page: the
// instructions are rich text with images, so a textarea would show HTML.
function EditTaskForm({ task }: { task: Task }) {
  const { taskId } = useParams<{ taskId: string }>();
  const router = useRouter();
  const queryClient = useQueryClient();
  const [isActive, setIsActive] = useState(task.is_active ?? true);
  const [dirty, setDirty] = useState(false);
  const [confirming, setConfirming] = useState(false);

  const save = async (values: TaskEditorValues) => {
    const { agent_id, ...rest } = values;
    await taskService.updateTask(taskId, {
      ...rest,
      is_active: isActive,
      // Only sent when changed: keeping an agent the user could not pick now is allowed.
      ...(agent_id !== task.agent_id ? { agent_id } : {}),
    });
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["task", taskId] }),
      queryClient.invalidateQueries({ queryKey: ["myTasks"] }),
      queryClient.invalidateQueries({ queryKey: ["tasksByClass"] }),
    ]);
    router.push(`/tasks/${taskId}`);
  };

  return (
    <DashboardLayout title={`Edit: ${task.title}`}>
      <div className="max-w-[720px] space-y-6">
        <Button variant="ghost" size="sm" onClick={() => (dirty ? setConfirming(true) : router.back())} className="text-muted-foreground -ml-2">
          <ArrowLeft className="w-4 h-4" />
          Back
        </Button>

        <div>
          <h2 className="text-2xl font-semibold">Edit task</h2>
          <p className="text-sm text-muted-foreground mt-1">{task.class_info?.name ?? "This task's class"}</p>
        </div>

        <div className="border rounded-lg p-6">
          <TaskEditorForm
            classId={task.class_id}
            task={task}
            onSubmit={save}
            onCancel={() => (dirty ? setConfirming(true) : router.back())}
            onDirtyChange={setDirty}
            extraDirty={isActive !== (task.is_active ?? true)}
            extra={
              <div className="space-y-2">
                <Label>Status</Label>
                <Select value={isActive ? "active" : "inactive"} onValueChange={(val) => setIsActive(val === "active")}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="active">Active — visible to students</SelectItem>
                    <SelectItem value="inactive">Inactive — hidden from students</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            }
          />
        </div>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Discard changes?"
        description="Your changes to this task will be lost."
        confirmLabel="Discard"
        cancelLabel="Keep editing"
        destructive
        onConfirm={() => router.back()}
      />
    </DashboardLayout>
  );
}

export default function EditTaskPage() {
  const { taskId } = useParams<{ taskId: string }>();
  const router = useRouter();

  const { data: task, isLoading: loadingTask, isError: taskError } = useQuery({
    queryKey: ["task", taskId],
    queryFn: () => taskService.getTaskDetail(taskId),
  });

  if (loadingTask) {
    return (
      <DashboardLayout title="Edit Task">
        <div className="flex items-center gap-2 py-8">
          <div className="w-5 h-5 border-2 border-primary border-t-transparent rounded-full animate-spin" />
          <p className="text-muted-foreground text-sm">Loading task...</p>
        </div>
      </DashboardLayout>
    );
  }

  if (taskError || !task) {
    return (
      <DashboardLayout title="Edit Task">
        <div className="space-y-4 py-8">
          <div className="flex items-center gap-2 text-destructive">
            <AlertCircle className="w-5 h-5" />
            <p>Task not found.</p>
          </div>
          <Button variant="secondary" onClick={() => router.push("/tasks")}>
            Back to tasks
          </Button>
        </div>
      </DashboardLayout>
    );
  }

  return <EditTaskForm key={task.id} task={task} />;
}
