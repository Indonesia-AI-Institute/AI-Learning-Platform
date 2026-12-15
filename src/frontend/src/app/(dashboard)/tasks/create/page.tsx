import { redirect } from "next/navigation";

// New tasks are made on the class detail's Tasks tab (D-030 Q-4).
export default async function CreateTaskPage({ searchParams }: { searchParams: Promise<{ class_id?: string }> }) {
  const { class_id } = await searchParams;
  redirect(class_id ? `/classes/${encodeURIComponent(class_id)}` : "/classes");
}
