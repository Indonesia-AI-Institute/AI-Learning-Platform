import { TeacherLiteracyScreen } from "@/components/literacy/TeacherLiteracyScreen";

// ?tab=bank or ?tab=graders opens an admin's tab (D-026).
export default async function LiteracyResultsPage({
  searchParams,
}: {
  searchParams: Promise<{ tab?: string | string[] }>;
}) {
  const { tab } = await searchParams;
  return <TeacherLiteracyScreen initialTab={typeof tab === "string" ? tab : null} />;
}
