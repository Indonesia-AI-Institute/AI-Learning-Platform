"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

import { useCurrentUser } from "@/hooks/useCurrentUser";
import { managesClasses } from "@/lib/roles";
import type { User } from "@/types/auth.types";

/**
 * A page meant for other roles sends the user to /no-access (PRD p.35,
 * WP-13b access sweep) instead of drawing its screen around the API's
 * refusals ("Requires student role", an empty teacher table). The API
 * still refuses every call itself; this only spares the wrong screen.
 * Nothing is drawn until the user is known.
 */
export function RequireRole({ allow, children }: { allow: (user: User) => boolean; children: React.ReactNode }) {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const allowed = !!user && allow(user);

  useEffect(() => {
    if (!isLoading && user && !allowed) router.replace("/no-access");
  }, [isLoading, user, allowed, router]);

  return allowed ? <>{children}</> : null;
}

export const isStudent = (user: User) => user.role === "student";

/** For a server page, which cannot pass a function to a client component. */
export function RequireManager({ children }: { children: React.ReactNode }) {
  return <RequireRole allow={managesClasses}>{children}</RequireRole>;
}
