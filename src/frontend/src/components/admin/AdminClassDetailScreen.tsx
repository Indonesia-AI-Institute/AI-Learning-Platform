"use client";

import { ClassDetailScreen } from "@/components/classes/ClassDetailScreen";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";

// The admin's class detail (D-008): the shared screen on the admin routes.
export function AdminClassDetailScreen({ classId }: { classId: string }) {
  const { allowed } = useRequireAdmin();
  return <ClassDetailScreen classId={classId} scope="admin" enabled={allowed} />;
}
