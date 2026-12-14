"use client";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { StudentClassesScreen } from "@/components/classes/StudentClassesScreen";
import { TeacherClassesScreen } from "@/components/classes/TeacherClassesScreen";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { managesClasses } from "@/lib/roles";

// Teachers (and admins) get the school's Classes page (PRD T-1..T-4);
// students their joined classes (S-3).
export default function ClassesPage() {
  const { user } = useCurrentUser();
  if (!user) {
    return (
      <DashboardLayout title="Classes">
        <p className="text-sm text-muted-foreground">Loading...</p>
      </DashboardLayout>
    );
  }
  if (managesClasses(user)) return <TeacherClassesScreen />;
  return <StudentClassesScreen />;
}
