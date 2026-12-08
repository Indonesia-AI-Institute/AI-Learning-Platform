import api from "@/lib/api";
import type { Task, TaskInput } from "@/types/task.types";

export const taskService = {
  getTasksByClass: async (classId: string): Promise<Task[]> => (await api.get<Task[]>(`/tasks/class/${classId}`)).data,

  getTaskDetail: async (taskId: string): Promise<Task> => (await api.get<Task>(`/tasks/${taskId}`)).data,

  createTask: async (classId: string, data: TaskInput): Promise<Task> =>
    (await api.post<Task>(`/tasks/class/${classId}`, data)).data,

  updateTask: async (taskId: string, data: Partial<TaskInput> & { is_active?: boolean }): Promise<Task> =>
    (await api.put<Task>(`/tasks/${taskId}`, data)).data,

  deleteTask: async (taskId: string): Promise<void> => {
    await api.delete(`/tasks/${taskId}`);
  },
};
