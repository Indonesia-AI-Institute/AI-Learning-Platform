import api from "@/lib/api";
import type { SetupAdminRequest, SetupStatus } from "@/types/admin.types";
import type { User } from "@/types/auth.types";

// First-run setup: creating the first admin with the server's setup code.
export const setupService = {

  getStatus: async (): Promise<SetupStatus> => {
    const response = await api.get<SetupStatus>("/setup/status");
    return response.data;
  },

  verifyCode: async (setup_code: string): Promise<void> => {
    await api.post("/setup/verify", { setup_code });
  },

  createAdmin: async (data: SetupAdminRequest): Promise<User> => {
    const response = await api.post<User>("/setup/admin", data);
    return response.data;
  },

};
