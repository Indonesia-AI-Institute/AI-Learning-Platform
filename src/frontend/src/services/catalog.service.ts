import api from "@/lib/api";
import type {
  AdminClass,
  AdminClassInput,
  AdminTask,
  AdminTaskInput,
  ClassMaterial,
  ClassState,
  ClassStudent,
  InviteCode,
} from "@/types/catalog.types";
import type { Enrollment } from "@/types/enrollment.types";

// A 25 MB upload on a slow school connection can take minutes; the shared
// instance has no timeout today, and this keeps one added later from
// cutting an upload off.
const UPLOAD_TIMEOUT_MS = 10 * 60_000;

// The admin classes screens (Go API only, admin only).
export const catalogService = {
  listTasks: async (classId: string): Promise<AdminTask[]> =>
    (await api.get<AdminTask[]>(`/admin/classes/${classId}/tasks`)).data,

  createTask: async (classId: string, data: AdminTaskInput): Promise<AdminTask> =>
    (await api.post<AdminTask>(`/admin/classes/${classId}/tasks`, data)).data,

  updateTask: async (id: string, data: AdminTaskInput): Promise<AdminTask> =>
    (await api.put<AdminTask>(`/admin/tasks/${id}`, data)).data,

  deleteTask: async (id: string): Promise<void> => {
    await api.delete(`/admin/tasks/${id}`);
  },

  listMaterials: async (classId: string): Promise<ClassMaterial[]> =>
    (await api.get<ClassMaterial[]>(`/admin/classes/${classId}/materials`)).data,

  uploadMaterial: (classId: string, file: File): Promise<ClassMaterial> =>
    uploadTo(`/admin/classes/${classId}/materials`, file),

  downloadMaterial: async (id: string): Promise<Blob> =>
    (await api.get<Blob>(`/admin/materials/${id}/download`, { responseType: "blob" })).data,

  deleteMaterial: async (id: string): Promise<void> => {
    await api.delete(`/admin/materials/${id}`);
  },

  listClasses: async (filter: { state?: ClassState; q?: string } = {}): Promise<AdminClass[]> =>
    (await api.get<AdminClass[]>("/admin/classes", { params: filter })).data,

  getClass: async (id: string): Promise<AdminClass> => (await api.get<AdminClass>(`/admin/classes/${id}`)).data,

  createClass: async (data: AdminClassInput): Promise<AdminClass> =>
    (await api.post<AdminClass>("/admin/classes", data)).data,

  updateClass: async (id: string, data: AdminClassInput): Promise<AdminClass> =>
    (await api.put<AdminClass>(`/admin/classes/${id}`, data)).data,

  deleteClass: async (id: string): Promise<void> => {
    await api.delete(`/admin/classes/${id}`);
  },

  // The current code while it is valid, or a new one; renew always makes a
  // new one, which stops the old one working.
  inviteCode: async (id: string, renew = false): Promise<InviteCode> =>
    (await api.post<InviteCode>(`/admin/classes/${id}/invite-code`, { renew })).data,

  listStudents: async (classId: string): Promise<ClassStudent[]> =>
    (await api.get<ClassStudent[]>(`/admin/classes/${classId}/students`)).data,

  removeStudent: async (classId: string, studentId: string): Promise<void> => {
    await api.delete(`/admin/classes/${classId}/students/${studentId}`);
  },

  // Students: join the class an invitation code opens. Joining a class
  // again returns the same enrollment (PRD C-4).
  joinWithCode: async (code: string): Promise<Enrollment> =>
    (await api.post<Enrollment>("/enrollments/join", { code })).data,
};

// One file per request. The explicit multipart type stops axios from
// turning the FormData into JSON (the instance defaults to JSON); the
// browser then sets the boundary itself.
function uploadTo(path: string, file: File): Promise<ClassMaterial> {
  const form = new FormData();
  form.append("file", file);
  return api.post<ClassMaterial>(path, form, {
    headers: { "Content-Type": "multipart/form-data" },
    timeout: UPLOAD_TIMEOUT_MS,
  }).then((r) => r.data);
}

// The class detail for its owner teacher (WP-8, D-030): the admin
// screens' reads under `/classes/{id}`, which the API opens to the owner
// and admins only. Task edit and delete are the teacher task routes.
export const ownClassService = {
  getClass: async (id: string): Promise<AdminClass> => (await api.get<AdminClass>(`/classes/${id}/card`)).data,

  listStudents: async (classId: string): Promise<ClassStudent[]> =>
    (await api.get<ClassStudent[]>(`/classes/${classId}/students`)).data,

  removeStudent: async (classId: string, studentId: string): Promise<void> => {
    await api.delete(`/classes/${classId}/students/${studentId}`);
  },

  listTasks: async (classId: string): Promise<AdminTask[]> =>
    (await api.get<AdminTask[]>(`/classes/${classId}/tasks`)).data,

  createTask: async (classId: string, data: AdminTaskInput): Promise<AdminTask> =>
    (await api.post<AdminTask>(`/classes/${classId}/tasks`, data)).data,

  updateTask: async (id: string, data: AdminTaskInput): Promise<unknown> => (await api.put(`/tasks/${id}`, data)).data,

  deleteTask: async (id: string): Promise<void> => {
    await api.delete(`/tasks/${id}`);
  },

  listMaterials: async (classId: string): Promise<ClassMaterial[]> =>
    (await api.get<ClassMaterial[]>(`/classes/${classId}/materials`)).data,

  uploadMaterial: (classId: string, file: File): Promise<ClassMaterial> => uploadTo(`/classes/${classId}/materials`, file),

  downloadMaterial: async (id: string): Promise<Blob> =>
    (await api.get<Blob>(`/materials/${id}/download`, { responseType: "blob" })).data,

  deleteMaterial: async (id: string): Promise<void> => {
    await api.delete(`/materials/${id}`);
  },
};
