import { AdminClassDetailScreen } from "@/components/admin/AdminClassDetailScreen";

// The id is handed down as a prop, as on /admin/users/[userId], so the
// screen stays a plain component that can be rendered and tested alone.
export default async function AdminClassDetailPage({
  params,
}: {
  params: Promise<{ classId: string }>;
}) {
  const { classId } = await params;
  return <AdminClassDetailScreen classId={classId} />;
}
