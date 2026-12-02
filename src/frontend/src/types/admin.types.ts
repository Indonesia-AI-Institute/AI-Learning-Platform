import type { User, UserRole, UserStatus } from "./auth.types";

export interface UserFilter {
  status?: UserStatus;
  role?: UserRole;
  q?: string;
}

export interface UserSummary {
  pending: number;
  active: number;
  rejected: number;
  suspended: number;
  /** Active accounts by role. */
  teachers: number;
  students: number;
  admins: number;
  courses: number;
  classes: number;
}

export interface CreateUserRequest {
  full_name: string;
  email: string;
  role: UserRole;
  id_number?: string | null;
}

/** Shown to the admin once, after creating a user or resetting a password. */
export interface UserWithPassword {
  user: User;
  temporary_password: string;
}

export interface SetupStatus {
  setup_required: boolean;
}

export interface SetupAdminRequest {
  setup_code: string;
  full_name: string;
  email: string;
  id_number: string;
  password: string;
}
