import api from "@/lib/api";
import type { AgentInput, TutorAgent } from "@/types/agent.types";

// Tutor agents: management is admin only (/admin/agents); /agents is the
// task form's picker, for anyone who manages courses.
export const agentService = {
  list: async (): Promise<TutorAgent[]> => {
    const response = await api.get<TutorAgent[]>("/admin/agents");
    return response.data;
  },

  // What the current user may attach to a task, default first.
  usable: async (): Promise<TutorAgent[]> => {
    const response = await api.get<TutorAgent[]>("/agents");
    return response.data;
  },

  create: async (data: AgentInput): Promise<TutorAgent> => {
    const response = await api.post<TutorAgent>("/admin/agents", data);
    return response.data;
  },

  update: async (id: string, data: AgentInput): Promise<TutorAgent> => {
    const response = await api.put<TutorAgent>(`/admin/agents/${id}`, data);
    return response.data;
  },

  // 409 for the default agent: another must be made the default first.
  remove: async (id: string): Promise<void> => {
    await api.delete(`/admin/agents/${id}`);
  },

  makeDefault: async (id: string): Promise<TutorAgent[]> => {
    const response = await api.post<TutorAgent[]>(`/admin/agents/${id}/default`);
    return response.data;
  },

  duplicate: async (id: string): Promise<TutorAgent> => {
    const response = await api.post<TutorAgent>(`/admin/agents/${id}/duplicate`);
    return response.data;
  },
};
