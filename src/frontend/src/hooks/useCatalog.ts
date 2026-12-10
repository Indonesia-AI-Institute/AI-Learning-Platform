"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { catalogService } from "@/services/catalog.service";
import { classService } from "@/services/class.service";
import type { AdminClassInput, AdminTaskInput, ClassCopyInput, ClassScope, InviteCode } from "@/types/catalog.types";

// Query keys of the admin classes screens. Counts on one screen depend on
// writes made on another (a task changes its class's card, a removed
// student changes the class's card), so writes refresh every list.
export const catalogKeys = {
  tasks: (id: string) => ["adminClassTasks", id] as const,
  materials: (id: string) => ["adminClassMaterials", id] as const,
  classes: ["adminClasses"] as const,
  class: (id: string) => ["adminClass", id] as const,
  students: (id: string) => ["adminClassStudents", id] as const,
  chats: (id: string) => ["adminClassChats", id] as const,
  schoolClasses: ["schoolClasses"] as const,
};

const CATALOG_ROOTS = [
  "adminClassTasks", "adminClassMaterials",
  "adminClasses", "adminClass", "adminClassStudents", "adminClassChats",
  "schoolClasses", "myClasses", "teacherDashboard",
];

function useRefresh() {
  const queryClient = useQueryClient();
  return () => {
    for (const root of CATALOG_ROOTS) queryClient.invalidateQueries({ queryKey: [root] });
    // The tutor-agent screen counts the tasks that use each agent.
    queryClient.invalidateQueries({ queryKey: ["adminAgents"] });
  };
}

export function useTaskMutations(classId: string) {
  const refresh = useRefresh();
  return {
    create: useMutation({ mutationFn: (data: AdminTaskInput) => catalogService.createTask(classId, data), onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, data }: { id: string; data: AdminTaskInput }) => catalogService.updateTask(id, data),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => catalogService.deleteTask(id), onSuccess: refresh }),
  };
}

export function useMaterialMutations(classId: string) {
  const refresh = useRefresh();
  return {
    // Files go one after another: each is up to 25 MB, and sending them all
    // at once would only make every one of them slower.
    upload: useMutation({
      mutationFn: async (files: File[]) => {
        const failed: { name: string; error: unknown }[] = [];
        for (const file of files) {
          try {
            await catalogService.uploadMaterial(classId, file);
          } catch (error) {
            failed.push({ name: file.name, error });
          }
        }
        return failed;
      },
      onSettled: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => catalogService.deleteMaterial(id), onSuccess: refresh }),
  };
}

// Class writes for the admin's screens (`/admin/classes`) or a teacher's own
// classes (`/classes`); a copy has one route for both (D-018).
interface ClassRoutes {
  create: (data: AdminClassInput) => Promise<unknown>;
  update: (id: string, data: AdminClassInput) => Promise<unknown>;
  remove: (id: string) => Promise<void>;
  inviteCode: (id: string, renew: boolean) => Promise<InviteCode>;
}

const CLASS_ROUTES: Record<ClassScope, ClassRoutes> = {
  admin: {
    create: (data: AdminClassInput) => catalogService.createClass(data),
    update: (id: string, data: AdminClassInput) => catalogService.updateClass(id, data),
    remove: (id: string) => catalogService.deleteClass(id),
    inviteCode: (id: string, renew: boolean) => catalogService.inviteCode(id, renew),
  },
  teacher: {
    create: (data: AdminClassInput) => classService.createClass(data),
    update: (id: string, data: AdminClassInput) => classService.updateClass(id, data),
    remove: (id: string) => classService.deleteClass(id),
    inviteCode: (id: string, renew: boolean) => classService.inviteCode(id, renew),
  },
};

export function classRoutes(scope: ClassScope) {
  return CLASS_ROUTES[scope];
}

export function useClassMutations(scope: ClassScope = "admin") {
  const refresh = useRefresh();
  const routes = CLASS_ROUTES[scope];
  return {
    create: useMutation({ mutationFn: (data: AdminClassInput) => routes.create(data), onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, data }: { id: string; data: AdminClassInput }) => routes.update(id, data),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => routes.remove(id), onSuccess: refresh }),
    copy: useMutation({
      mutationFn: ({ id, data }: { id: string; data: ClassCopyInput }) => classService.copyClass(id, data),
      onSuccess: refresh,
    }),
    removeStudent: useMutation({
      mutationFn: ({ classId, studentId }: { classId: string; studentId: string }) =>
        catalogService.removeStudent(classId, studentId),
      onSuccess: refresh,
    }),
  };
}
