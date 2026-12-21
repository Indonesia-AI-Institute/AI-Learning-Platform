"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { AgentsScreen } from "@/components/agents/AgentsScreen";
import { useCurrentUser } from "@/hooks/useCurrentUser";

// A teacher's Tutor agents (PRD T-15, D-025). An admin manages agents at
// /admin/agents; a student has no agents page.
export default function TeacherAgentsPage() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  useEffect(() => {
    if (isLoading || !user || user.role === "teacher") return;
    router.replace(user.role === "admin" ? "/admin/agents" : "/no-access");
  }, [isLoading, user, router]);
  return <AgentsScreen scope="teacher" />;
}
