"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { catalogService, ownClassService } from "@/services/catalog.service";
import { classService } from "@/services/class.service";
import type {
  AdminClass, AdminClassInput, AdminTask, AdminTaskInput, ClassCopyInput, ClassMaterial, ClassScope, ClassStudent, InviteCode,
} from "@/types/catalog.types";

// Query keys of the admin classes screens. Counts on one screen depend on
// writes made on another (a task changes its class's card, a removed
// student changes the class's card), so writes refresh every list.
export const catalogKeys = {
  tasks: (id: string) => ["adminClassTasks", id] as const,
  materials: (id: string) => ["adminClassMaterials", id] as const,
  classes: ["adminClasses"] as const,
  class: (id: string) => ["adminClass", id] as const,
  students: (id: string) => ["adminClassStudents", id] as const,
  schoolClasses: ["schoolClasses"] as const,
};

const CATALOG_ROOTS = [
  "adminClassTasks", "adminClassMaterials",
  "adminClasses", "adminClass", "adminClassStudents", "classChats", "chatReview",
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

// The class detail's reads and writes: the admin's `/admin/...` routes, or
// the owner teacher's `/classes/{id}/...` ones (WP-8, D-030).
interface DetailRoutes {
  getClass: (id: string) => Promise<AdminClass>;
  listStudents: (classId: string) => Promise<ClassStudent[]>;
  removeStudent: (classId: string, studentId: string) => Promise<void>;
  listTasks: (classId: string) => Promise<AdminTask[]>;
  createTask: (classId: string, data: AdminTaskInput) => Promise<unknown>;
  updateTask: (id: string, data: AdminTaskInput) => Promise<unknown>;
  deleteTask: (id: string) => Promise<void>;
  listMaterials: (classId: string) => Promise<ClassMaterial[]>;
  uploadMaterial: (classId: string, file: File) => Promise<ClassMaterial>;
  downloadMaterial: (id: string) => Promise<Blob>;
  deleteMaterial: (id: string) => Promise<void>;
}

const DETAIL_ROUTES: Record<ClassScope, DetailRoutes> = { admin: catalogService, teacher: ownClassService };

export function detailRoutes(scope: ClassScope): DetailRoutes {
  return DETAIL_ROUTES[scope];
}

export function useTaskMutations(classId: string, scope: ClassScope = "admin") {
  const refresh = useRefresh();
  const routes = DETAIL_ROUTES[scope];
  return {
    create: useMutation({ mutationFn: (data: AdminTaskInput) => routes.createTask(classId, data), onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, data }: { id: string; data: AdminTaskInput }) => routes.updateTask(id, data),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => routes.deleteTask(id), onSuccess: refresh }),
  };
}

export function useMaterialMutations(classId: string, scope: ClassScope = "admin") {
  const refresh = useRefresh();
  const routes = DETAIL_ROUTES[scope];
  return {
    // Files go one after another: each is up to 25 MB, and sending them all
    // at once would only make every one of them slower.
    upload: useMutation({
      mutationFn: async (files: File[]) => {
        const failed: { name: string; error: unknown }[] = [];
        for (const file of files) {
          try {
            await routes.uploadMaterial(classId, file);
          } catch (error) {
            failed.push({ name: file.name, error });
          }
        }
        return failed;
      },
      onSettled: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => routes.deleteMaterial(id), onSuccess: refresh }),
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
        DETAIL_ROUTES[scope].removeStudent(classId, studentId),
      onSuccess: refresh,
    }),
  };
}
