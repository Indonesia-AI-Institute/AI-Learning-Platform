import api from "@/lib/api";
import {
  ChangePasswordRequest,
  LoginRequest,
  RegisterRequest,
  TokenResponse,
  User,
} from "@/types/auth.types";

export const authService = {

  login: async (data: LoginRequest): Promise<TokenResponse> => {
    const response = await api.post<TokenResponse>("/auth/login", data);
    return response.data;
  },

  /** Requests an account. It stays pending, with no session, until an admin approves it. */
  register: async (data: RegisterRequest): Promise<User> => {
    const response = await api.post<User>("/auth/register", data);
    return response.data;
  },

  changePassword: async (data: ChangePasswordRequest): Promise<User> => {
    const response = await api.post<User>("/auth/change-password", data);
    return response.data;
  },

  logout: async (): Promise<void> => {
    await api.post("/auth/logout");
  },

};
