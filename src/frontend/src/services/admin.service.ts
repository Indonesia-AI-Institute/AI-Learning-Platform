import api from "@/lib/api";
import type {
  AdminDashboardData,
  AdminUserDetail,
  AdminUserRow,
  ChangeRoleRequest,
  CreateUserRequest,
  ImportPreview,
  ImportResult,
  LiteracySettings,
  UserFilter,
  UserSummary,
  UserWithPassword,
} from "@/types/admin.types";
import type { User, UserRole } from "@/types/auth.types";

export type StatusAction = "approve" | "reject" | "suspend" | "reactivate";

// Creating an account costs one bcrypt hash (~335ms at the cost factor
// this platform shares with the Python backend), so a full 500-row import
// runs for roughly 40 seconds even across the API's worker pool. The
// shared axios instance sets no timeout at all today, which is why the
// import works; this pins a generous ceiling on the one call that needs
// it, so a default added to src/lib/api.ts later cannot cut a half-done
// import off mid-flight. Deliberately several times the measured worst
// case: the backend does not roll back, so giving up early would leave
// accounts created and their passwords unread.
const IMPORT_TIMEOUT_MS = 180_000;

// Account management, admin only.
export const adminService = {

  listUsers: async (filter: UserFilter = {}): Promise<AdminUserRow[]> => {
    const params = Object.fromEntries(
      Object.entries(filter).filter(([, v]) => v !== undefined && v !== "")
    );
    const response = await api.get<AdminUserRow[]>("/admin/users", { params });
    return response.data;
  },

  getUser: async (userId: string): Promise<AdminUserDetail> => {
    const response = await api.get<AdminUserDetail>(`/admin/users/${userId}`);
    return response.data;
  },

  getDashboard: async (): Promise<AdminDashboardData> => {
    const response = await api.get<AdminDashboardData>("/admin/dashboard");
    return response.data;
  },

  // Approve, confirming or changing the requested role (PRD R-7, AS-2).
  approve: async (userId: string, role?: UserRole): Promise<User> => {
    const response = await api.post<User>(`/admin/users/${userId}/approve`, role ? { role } : undefined);
    return response.data;
  },

  getLiteracySettings: async (): Promise<LiteracySettings> => {
    const response = await api.get<LiteracySettings>("/admin/settings/literacy");
    return response.data;
  },

  setLiteracySettings: async (requireLiteracyTest: boolean): Promise<LiteracySettings> => {
    const response = await api.put<LiteracySettings>("/admin/settings/literacy", {
      require_literacy_test: requireLiteracyTest,
    });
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

  // 409 when the change would break something the account still owns, or
  // would leave no admin: the message explains which.
  changeRole: async (userId: string, role: UserRole): Promise<User> => {
    const body: ChangeRoleRequest = { role };
    const response = await api.patch<User>(`/admin/users/${userId}/role`, body);
    return response.data;
  },

  resetPassword: async (userId: string): Promise<UserWithPassword> => {
    const response = await api.post<UserWithPassword>(`/admin/users/${userId}/reset-password`);
    return response.data;
  },

  // A dry run of a CSV user import: every line comes back judged, and
  // nothing is created. A whole-file problem (a missing column, an empty
  // file, more than 500 rows) is a 400 whose `detail` names the remedy.
  validateImport: async (csv: string): Promise<ImportPreview> => {
    const response = await api.post<ImportPreview>("/admin/users/import/validate", { csv });
    return response.data;
  },

  // The real import. Slow by construction — see IMPORT_TIMEOUT_MS — and
  // not transactional: a partial failure leaves the accounts it already
  // created. The temporary passwords in the response are the only copy.
  commitImport: async (csv: string): Promise<ImportResult> => {
    const response = await api.post<ImportResult>(
      "/admin/users/import",
      { csv },
      { timeout: IMPORT_TIMEOUT_MS }
    );
    return response.data;
  },

};
