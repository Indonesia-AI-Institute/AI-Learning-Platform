import { LiteracyAttemptScreen } from "@/components/literacy/LiteracyAttemptScreen";

// The id is handed down as a prop, as on /admin/classes/[classId], so the
// screen stays a plain component that can be rendered and tested alone.
export default async function LiteracyAttemptPage({
  params,
}: {
  params: Promise<{ attemptId: string }>;
}) {
  const { attemptId } = await params;
  return <LiteracyAttemptScreen attemptId={attemptId} />;
}
