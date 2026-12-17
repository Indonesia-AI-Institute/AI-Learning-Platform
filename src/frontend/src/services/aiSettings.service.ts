import api from "@/lib/api";
import type { LiteracySettings } from "@/types/admin.types";
import type {
  AdminSettings,
  AdminSettingsSave,
  AIConnection,
  ConnectionRequest,
  WebFetchSave,
  WebSearchSave,
  WebTestResult,
} from "@/types/aiSettings.types";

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

  // The Web search and fetch tab's Test buttons use the draft on screen (D-035).
  testSearch: async (search: WebSearchSave): Promise<WebTestResult> =>
    (await api.post<WebTestResult>("/admin/settings/web/test-search", { search })).data,

  testFetch: async (fetch: WebFetchSave, url: string): Promise<WebTestResult> =>
    (await api.post<WebTestResult>("/admin/settings/web/test-fetch", { fetch, url })).data,

  // P-0, saved on its own from the admin Literacy test page (D-035).
  getLiteracySettings: async (): Promise<LiteracySettings> =>
    (await api.get<LiteracySettings>("/admin/settings/literacy")).data,

  setLiteracySettings: async (on: boolean): Promise<LiteracySettings> =>
    (await api.put<LiteracySettings>("/admin/settings/literacy", { require_literacy_test: on })).data,
};
