"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { MoreHorizontal } from "lucide-react";

import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ApproveDialog } from "@/components/admin/ApproveDialog";
import { TemporaryPasswordDialog } from "@/components/admin/TemporaryPasswordDialog";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { getErrorMessage } from "@/lib/errors";
import { catalogService } from "@/services/catalog.service";
import type { StatusAction } from "@/services/admin.service";
import type { UserWithPassword } from "@/types/admin.types";
import type { User } from "@/types/auth.types";

export type UserAction = StatusAction | "reset-password";

// What an admin may do to an account in each status (the API enforces the
// same transitions).
export function actionsFor(user: User): UserAction[] {
  switch (user.status) {
    case "pending":
      return ["approve", "reject"];
    case "rejected":
      return ["approve"];
    case "active":
      return ["suspend", "reset-password"];
    case "suspended":
      return ["reactivate", "reset-password"];
  }
}

const LABELS: Record<UserAction, string> = {
  approve: "Approve",
  reject: "Reject",
  // D-038 B: the same words as the user detail.
  suspend: "Suspend account",
  reactivate: "Reactivate account",
  "reset-password": "Reset password",
};

const VARIANTS: Record<UserAction, "default" | "secondary" | "destructive"> = {
  approve: "default",
  reactivate: "default",
  reject: "destructive",
  suspend: "destructive",
  "reset-password": "secondary",
};

// Actions that lock someone out, or hand out a new password, ask first.
function confirmation(user: User, action: UserAction) {
  switch (action) {
    case "reject":
      return {
        title: "Reject this request?",
        description: `${user.full_name} will not be able to sign in. You can still approve the request later.`,
        destructive: true,
      };
    // PRD AS-3: the modal names the user, says they are signed out and
    // that their data is kept.
    case "suspend":
      return {
        title: `Suspend ${user.full_name}?`,
        description: "They are signed out at once and cannot sign in until an admin reactivates the account. Their data is kept.",
        destructive: true,
      };
    // A-3: reactivating asks first too (PRD p.16: each action has a modal).
    case "reactivate":
      return {
        title: `Reactivate ${user.full_name}?`,
        description: "They can sign in again with the same data.",
        destructive: false,
      };
    case "reset-password":
      return {
        title: `Reset ${user.full_name}'s password?`,
        description: "Their current password stops working. You get a temporary password to give them.",
        destructive: false,
      };
    default:
      return null;
  }
}

// PRD AS-3 (R-3): suspending a teacher who owns classes is blocked and
// "the modal lists them". The classes come from the admin class list.
function useOwnedClasses(user: User | null) {
  const teacher = user?.role === "teacher" ? user : null;
  return useQuery({
    queryKey: ["adminClasses", "owner", teacher?.id],
    queryFn: async () => (await catalogService.listClasses()).filter((c) => c.owner.id === teacher!.id).map((c) => c.name),
    enabled: !!teacher,
  });
}

// Runs account actions for a list of users: the confirmation, the call,
// and the temporary password a reset returns. Render `dialogs` once.
export function useUserActionFlow() {
  const { changeStatus, resetPassword } = useUserAdmin();
  const [confirming, setConfirming] = useState<{ user: User; action: UserAction } | null>(null);
  const [approving, setApproving] = useState<User | null>(null);
  const [reset, setReset] = useState<UserWithPassword | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const perform = (user: User, action: UserAction) => {
    setError(null);
    setBusyId(user.id);
    const done = { onSettled: () => { setBusyId(null); setConfirming(null); } };
    const failed = (err: unknown) => setError(getErrorMessage(err, `Could not ${LABELS[action].toLowerCase()} for ${user.full_name}.`));
    if (action === "reset-password") {
      resetPassword.mutate(user.id, { ...done, onSuccess: setReset, onError: failed });
    } else {
      changeStatus.mutate({ userId: user.id, action }, { ...done, onError: failed });
    }
  };

  // Approval always goes through the role picker (PRD AS-2, R-7).
  const run = (user: User, action: UserAction) => {
    setError(null);
    if (action === "approve") setApproving(user);
    else if (confirmation(user, action)) setConfirming({ user, action });
    else perform(user, action);
  };

  const pending = changeStatus.isPending || resetPassword.isPending;
  const c = confirming ? confirmation(confirming.user, confirming.action) : null;
  const suspending = confirming?.action === "suspend" ? confirming.user : null;
  const owned = useOwnedClasses(suspending);
  const blocked = !!suspending && (owned.data?.length ?? 0) > 0;
  const description = blocked && suspending ? (
    <>
      {suspending.full_name} owns these classes. Reassign them to another teacher before suspending the account.
      <ul aria-label="Classes owned" className="mt-2 list-disc pl-5 text-foreground">
        {owned.data!.map((name) => <li key={name}>{name}</li>)}
      </ul>
    </>
  ) : c?.description;

  const dialogs = (
    <>
      {confirming && c && (
        <ConfirmDialog
          open
          onOpenChange={(open) => { if (!open && !pending) setConfirming(null); }}
          title={c.title}
          description={description}
          confirmLabel={LABELS[confirming.action]}
          destructive={c.destructive}
          pending={pending}
          confirmDisabled={blocked || (!!suspending && owned.isLoading)}
          onConfirm={() => perform(confirming.user, confirming.action)}
        />
      )}
      <ApproveDialog user={approving} onClose={() => setApproving(null)} />
      <TemporaryPasswordDialog result={reset} reason="reset" onClose={() => setReset(null)} />
    </>
  );

  return { run, busyId, error, clearError: () => setError(null), dialogs };
}

interface UserActionButtonsProps {
  user: User;
  currentUserId?: string;
  busy: boolean;
  onAction: (user: User, action: UserAction) => void;
}

// The same actions as UserActionButtons, behind one icon button: for a
// table, where a column of buttons whose count and width vary by status
// cannot stay inside the visible area.
export function UserActionMenu({ user, currentUserId, busy, onAction }: UserActionButtonsProps) {
  if (user.id === currentUserId) {
    return <span className="text-xs text-muted-foreground">You</span>;
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="icon-sm" variant="ghost" disabled={busy} aria-label={`Actions for ${user.full_name}`}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {actionsFor(user).map((action) => (
          <DropdownMenuItem
            key={action}
            variant={VARIANTS[action] === "destructive" ? "destructive" : "default"}
            onSelect={() => onAction(user, action)}
          >
            {LABELS[action]}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function UserActionButtons({ user, currentUserId, busy, onAction }: UserActionButtonsProps) {
  if (user.id === currentUserId) {
    return <span className="text-xs text-muted-foreground">You</span>;
  }
  return (
    <div className="flex flex-wrap justify-end gap-1.5">
      {actionsFor(user).map((action) => (
        <Button
          key={action}
          size="sm"
          variant={VARIANTS[action]}
          disabled={busy}
          onClick={() => onAction(user, action)}
          aria-label={`${LABELS[action]} ${user.full_name}`}
        >
          {LABELS[action]}
        </Button>
      ))}
    </div>
  );
}
