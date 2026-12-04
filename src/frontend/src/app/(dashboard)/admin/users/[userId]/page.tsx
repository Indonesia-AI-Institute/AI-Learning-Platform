import { AdminUserDetailScreen } from "@/components/admin/AdminUserDetailScreen";

// The id is read here and handed down as a prop rather than being read from
// useParams in the screen, matching /admin/users: it keeps the screen a
// plain component that can be rendered (and tested) on its own.
export default async function AdminUserDetailPage({
  params,
}: {
  params: Promise<{ userId: string }>;
}) {
  const { userId } = await params;
  return <AdminUserDetailScreen userId={userId} />;
}
