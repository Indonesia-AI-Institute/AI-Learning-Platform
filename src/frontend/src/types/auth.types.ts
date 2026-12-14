export type UserRole = "student" | "teacher" | "admin";

/** Only ACTIVE accounts can sign in; a registration starts PENDING. */
export type UserStatus = "pending" | "active" | "rejected" | "suspended";

/** The roles anyone may request an account for. Admins are created by an admin. */
export type RegistrationRole = Exclude<UserRole, "admin">;

export interface User {
  id: string;
  full_name: string;
  email: string;
  role: UserRole;
  status: UserStatus;
  /** School-issued teacher/student/admin ID, checked by the approving admin. */
  id_number: string | null;
  /** Set after an admin creates the account or resets its password. */
  must_change_password: boolean;
  /** A student held at the literacy test until they submit it (PRD G-2);
   *  only on GET /auth/me. */
  literacy_test_required?: boolean;
  created_at: string;
  updated_at: string;
}

export interface TokenResponse {
  access_token: string;
  token_type: string;
  role: UserRole;
  must_change_password: boolean;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface RegisterRequest {
  full_name: string;
  email: string;
  password: string;
  role: RegistrationRole;
  id_number: string;
}

export interface ChangePasswordRequest {
  current_password: string;
  new_password: string;
}

/**
 * The `detail` of a 403 the app acts on: the account is not active, or the
 * user must set a new password first.
 */
export type AccountCode =
  | "account_pending"
  | "account_rejected"
  | "account_suspended"
  | "password_change_required"
  | "literacy_test_required";

export interface AccountDetail {
  code: AccountCode;
  message: string;
}
