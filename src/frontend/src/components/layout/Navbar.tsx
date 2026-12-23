"use client";

import { useState } from "react";
import { useAuth } from "@/hooks/useAuth";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { LogOut } from "lucide-react";

interface NavbarProps {
  title?: string;
}

export const LOGOUT_CONFIRM = {
  title: "Log out?",
  description: "You will need to sign in again to continue.",
  confirm: "Log out",
};

// Page header: the page title in the accent, the account action on the right.
// Logout asks first, so a stray click does not end the session mid-chat.
export function Navbar({ title }: NavbarProps) {
  const { logout, isLogoutLoading } = useAuth();
  const [confirmOpen, setConfirmOpen] = useState(false);

  return (
    <header className="flex h-14 shrink-0 items-center justify-between gap-4 border-b border-border bg-background px-8">
      <h1 className="type-page-title truncate">
        {title ?? "AI Learning Platform"}
      </h1>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={LOGOUT_CONFIRM.title}
        description={LOGOUT_CONFIRM.description}
        confirmLabel={isLogoutLoading ? "Logging out..." : LOGOUT_CONFIRM.confirm}
        onConfirm={() => logout(undefined, { onError: () => setConfirmOpen(false) })}
        pending={isLogoutLoading}
        trigger={
          <Button variant="secondary" size="sm" disabled={isLogoutLoading}>
            <LogOut />
            {isLogoutLoading ? "Logging out..." : "Logout"}
          </Button>
        }
      />
    </header>
  );
}
