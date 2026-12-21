import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { NoAccess } from "@/components/layout/NoAccess";

// Where a role is sent when it opens another role's page (PRD p.35, WP-13).
export default function NoAccessPage() {
  return (
    <DashboardLayout title="No access">
      <NoAccess />
    </DashboardLayout>
  );
}
