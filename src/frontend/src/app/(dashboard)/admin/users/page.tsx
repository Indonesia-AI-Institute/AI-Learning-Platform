import { AdminUsersScreen } from "@/components/admin/AdminUsersScreen";

export default async function AdminUsersPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string | string[] }>;
}) {
  const { status } = await searchParams;
  return <AdminUsersScreen initialStatus={typeof status === "string" ? status : null} />;
}
