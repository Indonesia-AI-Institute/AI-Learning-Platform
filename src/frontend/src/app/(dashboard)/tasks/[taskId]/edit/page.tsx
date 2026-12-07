"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { taskService } from "@/services/task.service";
import { getErrorMessage } from "@/lib/errors";
import { classService } from "@/services/class.service";
import { Task } from "@/types/task.types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ArrowLeft, AlertCircle } from "lucide-react";
import { TutorAgentSelect } from "@/components/tasks/TutorAgentSelect";

function resolveInitialClassId(task: Task): string {
  // The API returns class_id directly on some responses, class_info.id on others
  return task.class_id || task.class_info?.id || "";
}

function resolveInitialDueDate(task: Task): string {
  // due_date is an ISO datetime string; the date input only wants YYYY-MM-DD
  return task.due_date ? task.due_date.substring(0, 10) : "";
}

// Split from the page component so its form fields can initialize their
// state directly from the already-loaded `task` prop (lazy useState
// initializers) instead of syncing it in via a useEffect — the effect
// version triggers an extra render every time the query resolves.
function EditTaskForm({ task }: { task: Task }) {
  const { taskId } = useParams<{ taskId: string }>();
  const router = useRouter();
  const queryClient = useQueryClient();

  const [title, setTitle] = useState(task.title ?? "");
  const [description, setDescription] = useState(task.description ?? "");
  const [classId, setClassId] = useState(resolveInitialClassId(task));
  const [dueDate, setDueDate] = useState(resolveInitialDueDate(task));
  const [isActive, setIsActive] = useState(task.is_active ?? true);
  // Only sent when changed: a task following the default keeps following it.
  const [agentId, setAgentId] = useState<string | null>(task.agent_id ?? null);
  const [formError, setFormError] = useState("");

  const { data: classes, isLoading: loadingClasses } = useQuery({
    queryKey: ["myClasses"],
    queryFn: () => classService.getMyClasses(),
  });

  const updateMutation = useMutation({
    mutationFn: () => {
      if (!title.trim()) throw new Error("Title is required");

      return taskService.updateTask(taskId, {
        title: title.trim(),
        description: description.trim() || null,
        class_id: classId || undefined,
        due_date: dueDate ? new Date(dueDate + "T00:00:00").toISOString() : null,
        is_active: isActive,
        ...(agentId !== (task.agent_id ?? null) ? { agent_id: agentId } : {}),
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["task", taskId] });
      queryClient.invalidateQueries({ queryKey: ["myTasks"] });
      queryClient.invalidateQueries({ queryKey: ["tasksByClass"] });
      router.push(`/tasks/${taskId}`);
    },
    onError: (err: unknown) => {
      const fallback = err instanceof Error ? err.message : "Failed to update task. Please try again.";
      setFormError(getErrorMessage(err, fallback));
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError("");

    if (!title.trim()) {
      setFormError("Title cannot be empty.");
      return;
    }

    updateMutation.mutate();
  };

  return (
    <DashboardLayout title={`Edit: ${task.title}`}>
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

        <div>
          <h2 className="text-2xl font-semibold">Edit Task</h2>
          <p className="text-sm text-muted-foreground mt-1">
            Update the task details below
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-5 border rounded-lg p-6">

          <div className="space-y-2">
            <Label htmlFor="title">
              Task Title <span className="text-destructive">*</span>
            </Label>
            <Input
              id="title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Enter task title"
              required
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="description">Description</Label>
            <textarea
              id="description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Describe what students should do in this task..."
              className="w-full border rounded-md p-3 text-sm resize-none focus:outline-none focus:ring-2 focus:ring-ring min-h-[120px]"
              rows={5}
            />
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">

            <div className="space-y-2">
              <Label>Class</Label>
              {loadingClasses ? (
                <div className="h-10 border rounded-md flex items-center px-3">
                  <p className="text-sm text-muted-foreground">Loading...</p>
                </div>
              ) : (
                <Select
                  value={classId}
                  onValueChange={setClassId}
                >
                  <SelectTrigger>
                    <SelectValue placeholder="Select a class" />
                  </SelectTrigger>
                  <SelectContent>
                    {classes?.map((cls) => (
                      <SelectItem key={cls.id} value={cls.id}>
                        {cls.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>

            <div className="space-y-2">
              <Label htmlFor="due-date">Due Date</Label>
              <Input
                id="due-date"
                type="date"
                value={dueDate}
                onChange={(e) => setDueDate(e.target.value)}
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label>Status</Label>
            <Select
              value={isActive ? "active" : "inactive"}
              onValueChange={(val) => setIsActive(val === "active")}
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="active">Active — visible to students</SelectItem>
                <SelectItem value="inactive">Inactive — hidden from students</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <TutorAgentSelect value={agentId} onChange={setAgentId} />

          {formError && (
            <div className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2">
              <AlertCircle className="w-4 h-4 text-destructive shrink-0 mt-0.5" />
              <p className="text-sm text-destructive">{formError}</p>
            </div>
          )}

          <div className="flex gap-3 pt-2">
            <Button
              type="submit"
              disabled={updateMutation.isPending}
            >
              {updateMutation.isPending ? (
                <span className="flex items-center gap-2">
                  <span className="w-4 h-4 border-2 border-current border-t-transparent rounded-full animate-spin" />
                  Saving...
                </span>
              ) : (
                "Save changes"
              )}
            </Button>
            <Button
              type="button"
              variant="secondary"
              onClick={() => router.back()}
              disabled={updateMutation.isPending}
            >
              Cancel
            </Button>
          </div>

        </form>
      </div>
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
