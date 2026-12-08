import api from "@/lib/api";
import type { Class, ClassInput } from "@/types/class.types";

export const classService = {
  getMyClasses: async (): Promise<Class[]> => (await api.get<Class[]>("/classes/")).data,

  getClassDetail: async (classId: string): Promise<Class> => (await api.get<Class>(`/classes/${classId}`)).data,

  createClass: async (data: ClassInput): Promise<Class> => (await api.post<Class>("/classes/", data)).data,

  updateClass: async (classId: string, data: ClassInput): Promise<Class> =>
    (await api.put<Class>(`/classes/${classId}`, data)).data,

  deleteClass: async (classId: string): Promise<void> => {
    await api.delete(`/classes/${classId}`);
  },
};
