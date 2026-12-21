import { Badge } from "@/components/ui/badge";
import { ROLE_LABEL } from "@/lib/adminUsers";
import type { UserRole, UserStatus } from "@/types/auth.types";

const STATUS: Record<UserStatus, { label: string; variant: "warning" | "success" | "error" | "neutral" }> = {
  pending: { label: "Pending approval", variant: "warning" },
  active: { label: "Active", variant: "success" },
  rejected: { label: "Rejected", variant: "error" },
  // D-038 B: "Suspended" on every screen (the PRD says Deactivated).
  suspended: { label: "Suspended", variant: "error" },
};

export function UserStatusBadge({ status }: { status: UserStatus }) {
  const s = STATUS[status];
  return (
    <Badge variant={s.variant} dot>
      {s.label}
    </Badge>
  );
}

// "Must change password" is a flag on an Active account, not a state of
// its own (PRD p.4, D-021): a tag beside the status badge.
export function MustChangeTag() {
  return (
    <span className="rounded-full bg-warning-soft px-2 py-0.5 text-2xs font-semibold whitespace-nowrap text-warning">
      Must change password
    </span>
  );
}

// Admin filled, Teacher tinted, Student neutral, as in the designs.
export function RolePill({ role }: { role: UserRole }) {
  return (
    <Badge
      variant={role === "teacher" ? "accent" : "neutral"}
      className={role === "admin" ? "bg-primary text-primary-foreground" : undefined}
    >
      {ROLE_LABEL[role]}
    </Badge>
  );
}
