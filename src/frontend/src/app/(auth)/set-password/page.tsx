import { AuthShell } from "@/components/auth/AuthShell";
import { SetPasswordForm } from "@/components/auth/SetPasswordForm";

// Signed in, but the API answers every other route with
// password_change_required until this form succeeds.
export default function SetPasswordPage() {
  return (
    <AuthShell centered>
      <SetPasswordForm />
    </AuthShell>
  );
}
