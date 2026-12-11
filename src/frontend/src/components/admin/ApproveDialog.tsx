"use client";

import { useState } from "react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { getErrorMessage } from "@/lib/errors";
import { isPersonalEmail, ROLE_LABEL } from "@/lib/adminUsers";
import type { User } from "@/types/auth.types";

type ApprovableRole = "teacher" | "student";

const ROLE_OPTIONS = [
  { value: "teacher", label: "Teacher" },
  { value: "student", label: "Student" },
] as const;

// PRD AS-2, R-7: approving confirms the requested role or changes it,
// between Teacher and Student (an Admin is only ever created by an Admin).
// The user can sign in as soon as it succeeds. A refusal (say, the account
// already has class data for its role) keeps the dialog open with the
// API's own words.
export function ApproveDialog({ user, onClose }: { user: User | null; onClose: () => void }) {
  return (
    <Dialog open={user !== null} onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent className="max-w-[460px] gap-4 p-5">
        {/* Keyed so each user starts from the role they asked for. */}
        {user && <ApproveForm key={user.id} user={user} onClose={onClose} />}
      </DialogContent>
    </Dialog>
  );
}

function ApproveForm({ user, onClose }: { user: User; onClose: () => void }) {
  const { approve } = useUserAdmin();
  const requested: ApprovableRole = user.role === "teacher" ? "teacher" : "student";
  const [role, setRole] = useState<ApprovableRole>(requested);

  const submit = () =>
    approve.mutate({ userId: user.id, role }, { onSuccess: () => { approve.reset(); onClose(); } });

  return (
    <>
      <DialogHeader>
        <DialogTitle>Approve {user.full_name}?</DialogTitle>
        <DialogDescription>
          They asked to join as a {ROLE_LABEL[requested].toLowerCase()}. Confirm the role or change
          it. They can sign in right away.
        </DialogDescription>
      </DialogHeader>

      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 rounded-lg bg-muted px-3.5 py-3 text-sm">
        <dt className="text-muted-foreground">Email</dt>
        <dd className="min-w-0 [overflow-wrap:anywhere]">{user.email}</dd>
        <dt className="text-muted-foreground">ID</dt>
        <dd className="font-mono text-xs leading-5">{user.id_number ?? "No ID"}</dd>
      </dl>
      {isPersonalEmail(user.email) && (
        <p className="text-xs font-semibold text-warning">Personal email, verify the ID before approving.</p>
      )}

      <div className="flex flex-col gap-1.5">
        <span id="approve-role-label" className="text-sm font-semibold">Role</span>
        <SegmentedControl
          value={role}
          onValueChange={setRole}
          options={ROLE_OPTIONS}
          labelledBy="approve-role-label"
        />
      </div>

      {approve.error && (
        <Alert variant="error">{getErrorMessage(approve.error, `${user.full_name} could not be approved.`)}</Alert>
      )}

      <div className="flex justify-end gap-2">
        <Button variant="secondary" onClick={onClose} disabled={approve.isPending}>Cancel</Button>
        <Button onClick={submit} disabled={approve.isPending}>
          {approve.isPending ? "Approving..." : `Approve as ${ROLE_LABEL[role].toLowerCase()}`}
        </Button>
      </div>
    </>
  );
}
