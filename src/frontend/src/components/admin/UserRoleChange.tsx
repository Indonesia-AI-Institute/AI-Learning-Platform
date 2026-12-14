"use client";

import { useState } from "react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { roleLock } from "@/lib/adminUsers";
import { getErrorMessage } from "@/lib/errors";
import type { RoleOption } from "@/types/admin.types";
import type { User, UserRole } from "@/types/auth.types";

const ROLE_LABEL: Record<UserRole, string> = {
  student: "Student",
  teacher: "Teacher",
  admin: "Admin",
};

const ROLES: UserRole[] = ["student", "teacher", "admin"];

// PRD p.4 and R-1: the API says which roles are open (own account, last
// admin, class data). A blocked role is disabled in the select with its
// reason; when every other role is blocked the select itself is locked.
// What the new role gives and takes away, in the admin's words.
const CONSEQUENCE: Record<UserRole, string> = {
  student: "They join classes and work through tasks in the chat. They lose every class they run.",
  teacher: "They create classes and tasks, and read the analytics of their own students.",
  admin: "They approve registrations, change roles and read every class and student in the school.",
};

// A role change is privileged and awkward to reverse, so it asks first —
// and the API refuses it outright while the account still owns classes or
// enrollments, or is the last admin. That refusal names what to fix, so it
// is shown exactly as the API wrote it.
export function UserRoleChange({ user, options = [] }: { user: User; options?: RoleOption[] }) {
  const { changeRole } = useUserAdmin();
  const [selected, setSelected] = useState<UserRole>(user.role);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const changed = selected !== user.role;
  const lock = roleLock(user.role, options);
  const blocked = (role: UserRole) => options.find((o) => o.role === role && !o.allowed);

  const submit = () => {
    setError(null);
    changeRole.mutate(
      { userId: user.id, role: selected },
      {
        onSuccess: () => setConfirming(false),
        onError: (err) => {
          setConfirming(false);
          // The server refused, so nothing changed. Put the control back to
          // the role the account actually has — leaving it on the attempted
          // one reads as though the change half-applied.
          setSelected(user.role);
          setError(getErrorMessage(err, `${user.full_name}'s role could not be changed.`));
        },
      }
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-end gap-2">
        <div className="flex flex-col gap-1.5">
          <Select
            value={selected}
            onValueChange={(v) => { setSelected(v as UserRole); setError(null); }}
            disabled={changeRole.isPending || lock !== null}
          >
            <SelectTrigger aria-label="Role" className="w-[170px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {ROLES.map((role) => (
                <SelectItem key={role} value={role} disabled={blocked(role) !== undefined}>
                  {ROLE_LABEL[role]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <Button
          disabled={!changed || changeRole.isPending || lock !== null}
          onClick={() => setConfirming(true)}
        >
          Change role
        </Button>
      </div>

      <p className="text-xs text-muted-foreground">
        {changed ? CONSEQUENCE[selected] : `Currently a ${ROLE_LABEL[user.role].toLowerCase()}. ${CONSEQUENCE[user.role]}`}
      </p>
      {lock ? (
        <p className="text-xs font-medium text-warning">{lock}</p>
      ) : options.some((o) => !o.allowed) && (
        <ul className="flex flex-col gap-0.5 text-xs text-muted-foreground">
          {options.filter((o) => !o.allowed).map((o) => (
            <li key={o.role}>{ROLE_LABEL[o.role]}: {o.reason}</li>
          ))}
        </ul>
      )}

      {error && <Alert variant="error">{error}</Alert>}

      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => { if (!open && !changeRole.isPending) setConfirming(false); }}
        title={`Make ${user.full_name} a ${ROLE_LABEL[selected].toLowerCase()}?`}
        description={`${CONSEQUENCE[selected]} Only another admin can change it back.`}
        confirmLabel={`Change to ${ROLE_LABEL[selected]}`}
        pending={changeRole.isPending}
        onConfirm={submit}
      />
    </div>
  );
}
