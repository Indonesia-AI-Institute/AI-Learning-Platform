import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { aiSettingsService } from "@/services/aiSettings.service";
import type { AdminSettings, AdminSettingsSave, ConnectionRequest } from "@/types/aiSettings.types";

export const SETTINGS_KEY = ["adminSettings"] as const;
export const CONNECTIONS_KEY = ["aiConnections"] as const;

export function useAdminSettings(enabled: boolean) {
  return useQuery({ queryKey: SETTINGS_KEY, queryFn: aiSettingsService.getSettings, enabled });
}

export function useAIConnections(enabled: boolean) {
  return useQuery({ queryKey: CONNECTIONS_KEY, queryFn: aiSettingsService.listConnections, enabled });
}

export function useSaveSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: AdminSettingsSave) => aiSettingsService.saveSettings(body),
    onSuccess: (saved: AdminSettings) => {
      queryClient.setQueryData(SETTINGS_KEY, saved);
      // Which jobs use a connection changes with the Chat model and prompts.
      void queryClient.invalidateQueries({ queryKey: CONNECTIONS_KEY });
    },
  });
}

/** Add, edit, remove and test a connection; each refreshes the table and the dashboard's unreachable count. */
export function useConnectionMutations() {
  const queryClient = useQueryClient();
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: CONNECTIONS_KEY });
    void queryClient.invalidateQueries({ queryKey: ["adminDashboard"] });
  };
  return {
    create: useMutation({ mutationFn: (body: ConnectionRequest) => aiSettingsService.createConnection(body), onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, body }: { id: string; body: ConnectionRequest }) => aiSettingsService.updateConnection(id, body),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: (id: string) => aiSettingsService.deleteConnection(id), onSuccess: refresh }),
    test: useMutation({ mutationFn: (id: string) => aiSettingsService.testConnection(id), onSuccess: refresh }),
  };
}
