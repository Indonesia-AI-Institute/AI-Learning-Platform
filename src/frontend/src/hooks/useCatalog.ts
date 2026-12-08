"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { catalogService } from "@/services/catalog.service";
import type { AdminClassInput, AdminTaskInput } from "@/types/catalog.types";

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
};

const CATALOG_ROOTS = [
  "adminClassTasks", "adminClassMaterials",
  "adminClasses", "adminClass", "adminClassStudents", "adminClassChats",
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

export function useClassMutations() {
  const refresh = useRefresh();
  return {
    create: useMutation({ mutationFn: (data: AdminClassInput) => catalogService.createClass(data), onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, data }: { id: string; data: AdminClassInput }) => catalogService.updateClass(id, data),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => catalogService.deleteClass(id), onSuccess: refresh }),
    removeStudent: useMutation({
      mutationFn: ({ classId, studentId }: { classId: string; studentId: string }) =>
        catalogService.removeStudent(classId, studentId),
      onSuccess: refresh,
    }),
  };
}
