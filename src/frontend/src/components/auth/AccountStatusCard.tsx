"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { CircleX, Clock3, CirclePause } from "lucide-react";

import { AuthIcon } from "@/components/auth/AuthShell";
import { Button } from "@/components/ui/button";
import { authService } from "@/services/auth.service";
import { cn } from "@/lib/utils";

export type AccountState = "pending" | "rejected" | "suspended";

const STATES: Record<AccountState, { title: string; body: string; hint: string; icon: React.ReactNode; iconClass: string }> = {
  pending: {
    title: "Waiting for admin approval",
    body: "Your request is in the queue. You can sign in as soon as an admin approves your account.",
    hint: "Please check back later. If it takes long, ask your school admin.",
    icon: <Clock3 />,
    iconClass: "bg-warning-soft text-warning",
  },
  rejected: {
    title: "Request not approved",
    body: "An admin did not approve this account request, so you cannot sign in with it.",
    hint: "Check that your ID is correct, then ask your school admin about it.",
    icon: <CircleX />,
    iconClass: "bg-destructive-soft text-destructive",
  },
  suspended: {
    title: "Account suspended",
    body: "An admin has paused this account, so you cannot sign in right now.",
    hint: "Ask your school admin to reactivate it.",
    icon: <CirclePause />,
    iconClass: "bg-neutral-soft text-ink-subtle",
  },
};

export function isAccountState(value: string | null): value is AccountState {
  return value === "pending" || value === "rejected" || value === "suspended";
}

export function AccountStatusCard({ state }: { state: AccountState }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [leaving, setLeaving] = useState(false);
  const s = STATES[state];

  // A user suspended mid-session still holds a session cookie, which would
  // let them back past the route guard: sign out before going to sign in.
  // Signing out without a session fails harmlessly.
  const backToSignIn = async () => {
    setLeaving(true);
    await authService.logout().catch(() => undefined);
    queryClient.clear();
    router.push("/login");
  };

  return (
    <div className="mx-auto flex w-full max-w-[520px] flex-col items-center gap-3 rounded-[20px] border border-border bg-card px-9 py-7 text-center">
      <AuthIcon className={cn(s.iconClass)}>{s.icon}</AuthIcon>
      <h1 className="font-display text-[22px] leading-[1.1] font-bold tracking-[-0.02em] text-primary">{s.title}</h1>
      <p className="max-w-[400px] text-[14px] leading-[1.55] text-ink-body">{s.body}</p>
      <p className="max-w-[400px] leading-normal text-muted-foreground">{s.hint}</p>
      <Button className="mt-2 h-12 px-5 text-[14px]" onClick={backToSignIn} disabled={leaving}>
        Back to sign in
      </Button>
    </div>
  );
}
