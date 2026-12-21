"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { isAdmin } from "@/lib/roles";

// Sends anyone but an admin to the no-access page (PRD p.35, WP-13). Only
// spares them a page of errors: the API refuses admin routes to everyone
// else regardless.
export function useRequireAdmin() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const allowed = isAdmin(user);

  useEffect(() => {
    if (!isLoading && user && !allowed) router.replace("/no-access");
  }, [isLoading, user, allowed, router]);

  return { user, allowed };
}
