"use client";

import { useQuery } from "@tanstack/react-query";

import { ClassesBoard } from "@/components/classes/ClassesBoard";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { catalogKeys } from "@/hooks/useCatalog";
import { classService } from "@/services/class.service";

// A teacher sees every class in the school (PRD T-1). Only their own get
// Edit, Delete, Manage and Invitation (T-2); any class can be copied (T-3,
// TS-2). Another teacher's class has no detail page in this release.
// "Manage class" opens today's teacher page until WP-8 (D-018 Q-3).
export function TeacherClassesScreen() {
  const { data, isLoading, isError } = useQuery({
    queryKey: catalogKeys.schoolClasses,
    queryFn: () => classService.listSchoolClasses(),
  });

  return (
    <DashboardLayout title="Classes">
      <ClassesBoard
        scope="teacher"
        intro="Every class in the school and its owner. You can manage, edit and delete only your own classes. Copy any class to start your own."
        classes={data}
        isLoading={isLoading}
        isError={isError}
        canManage={(c) => c.mine}
        manageHref={(c) => `/classes/${c.id}`}
      />
    </DashboardLayout>
  );
}
