"use client";

import { RequireRole } from "@/components/layout/RequireRole";
import { managesClasses } from "@/lib/roles";
import { Suspense } from "react";
import CreateClassContent from "./createClassContent";

function CreateClassPage() {
  return (
    <Suspense fallback={<div>Loading...</div>}>
      <CreateClassContent />
    </Suspense>
  );
}

// Another role gets the no-access page (WP-13b access sweep).
export default function Page() {
  return <RequireRole allow={managesClasses}><CreateClassPage /></RequireRole>;
}
