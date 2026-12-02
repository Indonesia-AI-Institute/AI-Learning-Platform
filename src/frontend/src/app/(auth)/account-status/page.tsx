"use client";

import { Suspense, useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";

import { AuthShell } from "@/components/auth/AuthShell";
import { AccountStatusCard, isAccountState } from "@/components/auth/AccountStatusCard";

// Where sign-in (or any request, after an admin acts) sends an account that
// is pending, rejected or suspended: /account-status?state=pending.
function AccountStatus() {
  const router = useRouter();
  const state = useSearchParams().get("state");
  const valid = isAccountState(state);

  useEffect(() => {
    if (!valid) router.replace("/login");
  }, [valid, router]);

  return valid ? <AccountStatusCard state={state} /> : null;
}

export default function AccountStatusPage() {
  return (
    <AuthShell centered>
      <Suspense fallback={null}>
        <AccountStatus />
      </Suspense>
    </AuthShell>
  );
}
