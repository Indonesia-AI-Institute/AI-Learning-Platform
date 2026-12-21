"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { AgentsScreen } from "@/components/agents/AgentsScreen";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { isAdmin } from "@/lib/roles";

export default function AdminAgentsPage() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  useEffect(() => {
    // A teacher's agents page is /agents; anyone else goes home.
    if (isLoading || !user || isAdmin(user)) return;
    router.replace(user.role === "teacher" ? "/agents" : "/no-access");
  }, [isLoading, user, router]);
  return <AgentsScreen scope="admin" />;
}
