import api from "@/lib/api";
import type { AgentInput, AgentWebTools, TutorAgent } from "@/types/agent.types";

// Tutor agents. /admin/agents: an admin's Shared agents (and every agent).
// /agents: the task form's picker for anyone who manages classes, and a
// teacher's own Private agents (PRD T-15, D-025).
export const agentService = {
  list: async (): Promise<TutorAgent[]> => {
    const response = await api.get<TutorAgent[]>("/admin/agents");
    return response.data;
  },

  // What the current user may attach to a task, default first. With a
  // class, what that class's owner may attach (T-8, WP-17): an admin
  // editing a teacher's task sees the teacher's Private agents, not their own.
  usable: async (classId?: string): Promise<TutorAgent[]> => {
    const response = await api.get<TutorAgent[]>("/agents", { params: classId ? { class_id: classId } : undefined });
    return response.data;
  },

  // Whether Settings has web search and fetch on, for the form's switches.
  webTools: async (): Promise<AgentWebTools> => (await api.get<AgentWebTools>("/agents/web-tools")).data,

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

  // A teacher's own Private agents. Another teacher's is 404, a Shared one
  // 403, and an agent in use 409 on delete.
  createMine: async (data: AgentInput): Promise<TutorAgent> => {
    const response = await api.post<TutorAgent>("/agents", data);
    return response.data;
  },

  updateMine: async (id: string, data: AgentInput): Promise<TutorAgent> => {
    const response = await api.put<TutorAgent>(`/agents/${id}`, data);
    return response.data;
  },

  removeMine: async (id: string): Promise<void> => {
    await api.delete(`/agents/${id}`);
  },

  // Any agent the teacher can see, into a new Private agent of theirs.
  duplicateMine: async (id: string): Promise<TutorAgent> => {
    const response = await api.post<TutorAgent>(`/agents/${id}/duplicate`);
    return response.data;
  },
};
