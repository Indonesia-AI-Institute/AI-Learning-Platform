import { redirect } from "next/navigation";

// Tasks are edited on the class detail's Tasks tab (D-030 Q-4); the task
// page links there.
export default async function EditTaskPage({ params }: { params: Promise<{ taskId: string }> }) {
  const { taskId } = await params;
  redirect(`/tasks/${encodeURIComponent(taskId)}`);
}
