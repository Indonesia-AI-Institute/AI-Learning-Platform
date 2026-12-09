"use client";

import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { ArrowLeft } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { TaskEditorForm, type TaskEditorValues } from "@/components/tasks/TaskEditorForm";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { taskService } from "@/services/task.service";

// The same form as the admin's task dialog (D-009): instructions are
// required rich text (PRD TS-4), which the old one-line input was not.
export default function CreateTaskContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const [dirty, setDirty] = useState(false);
  const [confirming, setConfirming] = useState(false);

  // A task belongs to one class: the class page passes it.
  const classId = searchParams.get("class_id") ?? "";
  const leave = () => (dirty ? setConfirming(true) : router.back());

  const create = async (values: TaskEditorValues) => {
    await taskService.createTask(classId, values);
    await queryClient.invalidateQueries({ queryKey: ["tasksByClass"] });
    router.back();
  };

  return (
    <DashboardLayout title="Create Task">
      <div className="max-w-[720px] space-y-6">
        <Button variant="ghost" size="sm" onClick={leave} className="text-muted-foreground -ml-2">
          <ArrowLeft className="w-4 h-4" />
          Back
        </Button>

        <div>
          <h2 className="text-2xl font-semibold">Create a task</h2>
          <p className="text-muted-foreground text-sm mt-1">Students will use AI to work on this task.</p>
        </div>

        <div className="border rounded-lg p-5">
          {classId ? (
            <TaskEditorForm classId={classId} onSubmit={create} onCancel={leave} onDirtyChange={setDirty} />
          ) : (
            <p className="text-sm text-destructive">Open a class and add the task from there.</p>
          )}
        </div>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Discard changes?"
        description="This task has not been created yet."
        confirmLabel="Discard"
        cancelLabel="Keep editing"
        destructive
        onConfirm={() => router.back()}
      />
    </DashboardLayout>
  );
}
