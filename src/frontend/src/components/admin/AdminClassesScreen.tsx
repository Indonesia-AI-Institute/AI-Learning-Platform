"use client";

import { useQuery } from "@tanstack/react-query";

import { ClassesBoard } from "@/components/classes/ClassesBoard";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { catalogKeys } from "@/hooks/useCatalog";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { catalogService } from "@/services/catalog.service";

// The admin manages every class (PRD A-10..A-12).
export function AdminClassesScreen() {
  const { allowed } = useRequireAdmin();
  const { data, isLoading, isError } = useQuery({
    queryKey: catalogKeys.classes,
    queryFn: () => catalogService.listClasses(),
    enabled: allowed,
  });

  return (
    <DashboardLayout title="Classes">
      {/* The Chats tab is hidden until WP-6, so the design's "and chats" is left out. */}
      <ClassesBoard
        scope="admin"
        intro="Every class in the school and the teacher who runs it. Open a class to manage its tasks, materials, students and chats."
        classes={data}
        isLoading={isLoading || !allowed}
        isError={isError}
        canManage={() => true}
        manageHref={(c) => `/admin/classes/${c.id}`}
      />
    </DashboardLayout>
  );
}
