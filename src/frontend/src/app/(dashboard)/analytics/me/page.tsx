"use client";

import { RequireRole, isStudent } from "@/components/layout/RequireRole";
import { useQuery } from "@tanstack/react-query";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { analyticsService } from "@/services/analytics.service";
import { StatCard } from "@/components/dashboard/StatCard";
import { formatDuration } from "@/components/dashboard/StudentDashboard";

function MyAnalyticsPage() {
  const { data: analytics, isLoading: loadingAnalytics } = useQuery({
    queryKey: ["myAnalytics"],
    queryFn: () => analyticsService.getMyAnalytics(),
  });

  return (
    <DashboardLayout title="My Analytics">
      <div className="space-y-6">

        <div>
          <h2 className="text-2xl font-semibold">My Analytics</h2>
          <p className="text-muted-foreground text-sm mt-1">
            Your chat activity
          </p>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          <StatCard title="Total Sessions" value={loadingAnalytics ? "—" : (analytics?.total_sessions ?? 0)} description="Completed sessions" />
          <StatCard title="Total Prompts" value={loadingAnalytics ? "—" : (analytics?.total_prompts ?? 0)} description="Messages sent" />
          <StatCard title="Tokens Used" value={loadingAnalytics ? "—" : (analytics?.total_tokens ?? 0).toLocaleString()} description="LLM tokens" />
          <StatCard title="Learning Time" value={loadingAnalytics ? "—" : formatDuration(analytics?.total_duration_seconds ?? 0)} description="Active chat time" />
        </div>

        {/* Token breakdown */}
        {analytics && analytics.total_tokens > 0 && (
          <div className="border rounded-lg p-5 space-y-2">
            <p className="text-sm font-medium">Token breakdown</p>
            <div className="space-y-1.5">
              <div className="flex justify-between text-sm">
                <span className="text-muted-foreground">Input tokens</span>
                <span className="font-medium">{analytics.total_prompt_tokens.toLocaleString()}</span>
              </div>
              <div className="flex justify-between text-sm">
                <span className="text-muted-foreground">Output tokens</span>
                <span className="font-medium">{analytics.total_completion_tokens.toLocaleString()}</span>
              </div>
              <div className="border-t pt-1.5 flex justify-between text-sm font-medium">
                <span>Total</span>
                <span>{analytics.total_tokens.toLocaleString()}</span>
              </div>
            </div>
          </div>
        )}

      </div>
    </DashboardLayout>
  );
}

// Another role gets the no-access page (WP-13b access sweep).
export default function Page() {
  return <RequireRole allow={isStudent}><MyAnalyticsPage /></RequireRole>;
}
