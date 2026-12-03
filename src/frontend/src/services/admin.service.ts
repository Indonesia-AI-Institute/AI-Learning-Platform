import api from "@/lib/api";
import type {
  CreateUserRequest,
  UserFilter,
  UserSummary,
  UserWithPassword,
} from "@/types/admin.types";
import type { User } from "@/types/auth.types";

export type StatusAction = "approve" | "reject" | "suspend" | "reactivate";

// Account management, admin only.
export const adminService = {

  listUsers: async (filter: UserFilter = {}): Promise<User[]> => {
    const params = Object.fromEntries(
      Object.entries(filter).filter(([, v]) => v !== undefined && v !== "")
    );
    const response = await api.get<User[]>("/admin/users", { params });
    return response.data;
  },

  getSummary: async (): Promise<UserSummary> => {
    const response = await api.get<UserSummary>("/admin/users/summary");
    return response.data;
  },

  createUser: async (data: CreateUserRequest): Promise<UserWithPassword> => {
    const response = await api.post<UserWithPassword>("/admin/users", data);
    return response.data;
  },

  changeStatus: async (userId: string, action: StatusAction): Promise<User> => {
    const response = await api.post<User>(`/admin/users/${userId}/${action}`);
    return response.data;
  },

  resetPassword: async (userId: string): Promise<UserWithPassword> => {
    const response = await api.post<UserWithPassword>(`/admin/users/${userId}/reset-password`);
    return response.data;
  },

};
