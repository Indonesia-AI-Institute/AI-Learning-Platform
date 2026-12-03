"use client";

import { useAuth } from "@/hooks/useAuth";
import { Button } from "@/components/ui/button";
import { LogOut } from "lucide-react";

interface NavbarProps {
  title?: string;
}

// Page header: the page title in the accent, the account action on the right.
export function Navbar({ title }: NavbarProps) {
  const { logout, isLogoutLoading } = useAuth();

  return (
    <header className="flex h-14 shrink-0 items-center justify-between gap-4 border-b border-border bg-background px-8">
      <h1 className="type-page-title truncate">
        {title ?? "AI Learning Platform"}
      </h1>

      <Button
        variant="secondary"
        size="sm"
        onClick={() => logout()}
        disabled={isLogoutLoading}
      >
        <LogOut />
        {isLogoutLoading ? "Logging out..." : "Logout"}
      </Button>
    </header>
  );
}
