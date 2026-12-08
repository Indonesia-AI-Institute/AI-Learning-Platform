import { Badge } from "@/components/ui/badge";
import { CLASS_STATE_LABEL } from "@/lib/catalog";
import type { ClassState } from "@/types/class.types";

const STATE_BADGE = { upcoming: "accent", active: "success", ended: "neutral" } as const;

/** Upcoming, Active or Ended, decided from the class dates in Asia/Jakarta. */
export function ClassStateBadge({ state }: { state: ClassState }) {
  return <Badge variant={STATE_BADGE[state]} dot>{CLASS_STATE_LABEL[state]}</Badge>;
}
