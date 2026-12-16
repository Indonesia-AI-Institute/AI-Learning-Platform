import api from "@/lib/api";
import type { ClassMaterial } from "@/types/catalog.types";
import type { AdminClass, ClassCopyInput, InviteCode, SchoolClass } from "@/types/catalog.types";
import type { Class, ClassInput } from "@/types/class.types";

export const classService = {
  getMyClasses: async (): Promise<Class[]> => (await api.get<Class[]>("/classes/")).data,

  getClassDetail: async (classId: string): Promise<Class> => (await api.get<Class>(`/classes/${classId}`)).data,

  /** A class's files, for its managers and enrolled students (S-7, SS-5). */
  listMaterials: async (classId: string): Promise<ClassMaterial[]> =>
    (await api.get<ClassMaterial[]>(`/classes/${classId}/materials`)).data,

  downloadMaterial: async (id: string): Promise<Blob> =>
    (await api.get<Blob>(`/materials/${id}/download`, { responseType: "blob" })).data,

  createClass: async (data: ClassInput): Promise<Class> => (await api.post<Class>("/classes/", data)).data,

  updateClass: async (classId: string, data: ClassInput): Promise<Class> =>
    (await api.put<Class>(`/classes/${classId}`, data)).data,

  deleteClass: async (classId: string): Promise<void> => {
    await api.delete(`/classes/${classId}`);
  },

  /** Every class in the school, for the teacher's Classes page. */
  listSchoolClasses: async (): Promise<SchoolClass[]> => (await api.get<SchoolClass[]>("/classes/school")).data,

  /** Teachers copy to themselves; an admin names the owner. */
  copyClass: async (classId: string, data: ClassCopyInput): Promise<AdminClass> =>
    (await api.post<AdminClass>(`/classes/${classId}/copy`, data)).data,

  /** The invitation code of a class the user owns. */
  inviteCode: async (classId: string, renew = false): Promise<InviteCode> =>
    (await api.post<InviteCode>(`/classes/${classId}/invite-code`, { renew })).data,
};
