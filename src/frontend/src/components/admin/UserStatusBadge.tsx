import { Badge } from "@/components/ui/badge";
import type { UserStatus } from "@/types/auth.types";

const STATUS: Record<UserStatus, { label: string; variant: "warning" | "success" | "error" | "neutral" }> = {
  pending: { label: "Pending", variant: "warning" },
  active: { label: "Active", variant: "success" },
  rejected: { label: "Rejected", variant: "error" },
  suspended: { label: "Suspended", variant: "neutral" },
};

export function UserStatusBadge({ status }: { status: UserStatus }) {
  const s = STATUS[status];
  return (
    <Badge variant={s.variant} dot>
      {s.label}
    </Badge>
  );
}
