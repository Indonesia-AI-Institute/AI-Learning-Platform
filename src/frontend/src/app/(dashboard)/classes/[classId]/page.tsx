"use client";

import { useEffect } from "react";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { ClassDetailScreen } from "@/components/classes/ClassDetailScreen";
import { StudentClassDetailScreen } from "@/components/classes/StudentClassDetailScreen";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { isAdmin, managesClasses } from "@/lib/roles";

// Students get their class page (PRD S-4..S-8); the owner teacher gets the
// class detail (WP-8, D-030); an admin has their own (D-008). Another
// teacher's class answers 403 from the API, shown on the page (OTHER).
export default function ClassDetailPage() {
  const { classId } = useParams<{ classId: string }>();
  const router = useRouter();
  const { user } = useCurrentUser();
  const admin = isAdmin(user);

  useEffect(() => {
    if (admin) router.replace(`/admin/classes/${classId}`);
  }, [admin, classId, router]);

  if (!user || admin) {
    return (
      <DashboardLayout title="Class">
        <p className="text-sm text-muted-foreground">Loading...</p>
      </DashboardLayout>
    );
  }
  if (!managesClasses(user)) return <StudentClassDetailScreen classId={classId} />;
  return <ClassDetailScreen classId={classId} scope="teacher" />;
}
