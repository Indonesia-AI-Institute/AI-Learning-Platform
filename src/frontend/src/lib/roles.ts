import type { User } from "@/types/auth.types";

/**
 * Whether the user gets the teacher view of classes, tasks and analytics:
 * teachers (for their own classes) and admins (for everyone's — the API
 * widens its ownership checks for them to match).
 */
export function managesClasses(user: Pick<User, "role"> | null | undefined): boolean {
  return user?.role === "teacher" || user?.role === "admin";
}

export function isAdmin(user: Pick<User, "role"> | null | undefined): boolean {
  return user?.role === "admin";
}
