import Link from "next/link";
import { ShieldOff } from "lucide-react";

import { Button } from "@/components/ui/button";

/** PRD p.35, no permission: the same message and a way home on every screen (WP-13). */
export const MSG_NO_ACCESS = "You don't have access to this page.";

export function NoAccess() {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-lg border border-border bg-card px-4 py-10 text-center">
      <ShieldOff className="size-8 text-muted-foreground" aria-hidden />
      <p className="font-display text-base font-semibold">{MSG_NO_ACCESS}</p>
      <Button asChild variant="soft">
        <Link href="/dashboard">Go to dashboard</Link>
      </Button>
    </div>
  );
}
