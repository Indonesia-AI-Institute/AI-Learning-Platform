import api from "@/lib/api";
import { ChatSession, ChatHistoryResponse } from "@/types/chat.types";

export const chatService = {
  /** Start chat (SS-2): the student's one chat on the task, made the first time. */
  openChat: async (taskId: string): Promise<ChatSession> => {
    const response = await api.post<ChatSession>(`/chat/sessions/task/${taskId}`);
    return response.data;
  },

  getSessionById: async (sessionId: string): Promise<ChatSession> => {
    const response = await api.get<ChatSession>(`/chat/sessions/${sessionId}`);
    return response.data;
  },

  getMySessions: async (): Promise<ChatSession[]> => {
    const response = await api.get<ChatSession[]>("/chat/sessions/my");
    return response.data;
  },

  getHistory: async (sessionId: string): Promise<ChatHistoryResponse> => {
    const response = await api.get<ChatHistoryResponse>(
      `/chat/sessions/${sessionId}/history`
    );
    return response.data;
  },

  /** Complete task (S-6): final; the chat stays readable. */
  completeTask: async (sessionId: string): Promise<ChatSession> => {
    const response = await api.post<ChatSession>(`/chat/sessions/${sessionId}/complete`);
    return response.data;
  },
};
