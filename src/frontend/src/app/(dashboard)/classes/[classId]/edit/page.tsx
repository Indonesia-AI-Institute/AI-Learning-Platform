import { redirect } from "next/navigation";

// The class is edited from its detail page header (D-030 Q-4).
export default async function EditClassPage({ params }: { params: Promise<{ classId: string }> }) {
  const { classId } = await params;
  redirect(`/classes/${encodeURIComponent(classId)}`);
}
