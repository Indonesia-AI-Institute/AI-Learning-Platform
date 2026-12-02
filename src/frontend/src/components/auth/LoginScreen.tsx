"use client";

import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";

import { AuthShell } from "@/components/auth/AuthShell";
import { LoginForm } from "@/components/auth/LoginForm";
import { RoleShowcase } from "@/components/auth/RoleShowcase";
import { RequestAccountDialog } from "@/components/auth/RequestAccountDialog";
import { setupService } from "@/services/setup.service";
import type { RegistrationRole, UserRole } from "@/types/auth.types";

// Sign in, with the request-an-account dialog on top. /register opens it
// straight away.
export function LoginScreen({ requestOpen = false }: { requestOpen?: boolean }) {
  const router = useRouter();
  const [role, setRole] = useState<UserRole>("teacher");
  const [dialogOpen, setDialogOpen] = useState(requestOpen);
  const [requestRole, setRequestRole] = useState<RegistrationRole>("student");

  // A new installation has no admin yet: send the visitor to first-run
  // setup. An API without setup (the Python backend) answers 404, and the
  // sign-in form stays.
  const { data: setup } = useQuery({
    queryKey: ["setupStatus"],
    queryFn: setupService.getStatus,
    retry: false,
    refetchOnWindowFocus: false,
  });
  useEffect(() => {
    if (setup?.setup_required) router.replace("/setup");
  }, [setup, router]);

  const openRequest = (r: RegistrationRole) => {
    setRequestRole(r);
    setDialogOpen(true);
  };

  return (
    <>
      <AuthShell aside={<RoleShowcase role={role} />}>
        <LoginForm onRoleChange={setRole} onRequestAccount={openRequest} />
      </AuthShell>
      <RequestAccountDialog open={dialogOpen} onOpenChange={setDialogOpen} defaultRole={requestRole} />
    </>
  );
}
