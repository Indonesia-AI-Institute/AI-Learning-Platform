"use client";

import { RequireRole, isStudent } from "@/components/layout/RequireRole";
import { StudentLiteracyTestScreen } from "@/components/literacy/StudentLiteracyTestScreen";

// Students only; a teacher or admin gets the no-access page (WP-13b).
export default function LiteracyTestPage() {
  return <RequireRole allow={isStudent}><StudentLiteracyTestScreen /></RequireRole>;
}
