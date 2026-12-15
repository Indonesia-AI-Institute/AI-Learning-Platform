import api from "@/lib/api";
import { ClassAnalyticsResponse, StudentAnalytics, StudentAnalyticsSummary } from "@/types/analytics.types";
import { ChatSession, ChatHistoryResponse } from "@/types/chat.types";

export const analyticsService = {
  getMyAnalytics: async (): Promise<StudentAnalytics> => {
    const response = await api.get<StudentAnalytics>("/analytics/me");
    return response.data;
  },

  /** Per-student activity in a class or one task (teacher or admin). */
  getClassActivity: async (classId: string): Promise<StudentAnalyticsSummary[]> => {
    const response = await api.get<ClassAnalyticsResponse>(`/analytics/class/${classId}`);
    return response.data.students;
  },

  getTaskActivity: async (taskId: string): Promise<StudentAnalyticsSummary[]> => {
    const response = await api.get<{ task_id: string; students: StudentAnalyticsSummary[] }>(`/analytics/task/${taskId}`);
    return response.data.students;
  },

  getStudentSessions: async (studentId: string, taskId?: string): Promise<ChatSession[]> => {
    const params = taskId ? `?task_id=${taskId}` : "";
    const response = await api.get<ChatSession[]>(`/chat/teacher/student/${studentId}/sessions${params}`);
    return response.data;
  },

  getSessionHistory: async (sessionId: string): Promise<ChatHistoryResponse> => {
    const response = await api.get<ChatHistoryResponse>(`/chat/teacher/sessions/${sessionId}/history`);
    return response.data;
  },
};