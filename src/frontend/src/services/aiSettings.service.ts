import api from "@/lib/api";
import type { AdminSettings, AdminSettingsSave, AIConnection, ConnectionRequest } from "@/types/aiSettings.types";

// Admin Settings (PRD P-0..P-5, D-027). Connections are saved by their own
// modal; the rest of the page by Save changes.
export const aiSettingsService = {
  getSettings: async (): Promise<AdminSettings> => (await api.get<AdminSettings>("/admin/settings")).data,

  saveSettings: async (body: AdminSettingsSave): Promise<AdminSettings> =>
    (await api.put<AdminSettings>("/admin/settings", body)).data,

  listConnections: async (): Promise<AIConnection[]> =>
    (await api.get<{ connections: AIConnection[] }>("/admin/ai-connections")).data.connections,

  createConnection: async (body: ConnectionRequest): Promise<AIConnection> =>
    (await api.post<AIConnection>("/admin/ai-connections", body)).data,

  updateConnection: async (id: string, body: ConnectionRequest): Promise<AIConnection> =>
    (await api.put<AIConnection>(`/admin/ai-connections/${id}`, body)).data,

  deleteConnection: async (id: string): Promise<void> => {
    await api.delete(`/admin/ai-connections/${id}`);
  },

  testConnection: async (id: string): Promise<AIConnection> =>
    (await api.post<AIConnection>(`/admin/ai-connections/${id}/test`)).data,
};
