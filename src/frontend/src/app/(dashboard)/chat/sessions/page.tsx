"use client";

import { RequireRole, isStudent } from "@/components/layout/RequireRole";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Badge } from "@/components/ui/badge";
import { chatService } from "@/services/chat.service";
import { MessageSquare } from "lucide-react";
import { STATUS_LABEL, STATUS_VARIANT } from "@/lib/taskStatus";

function ChatSessionsPage() {
  const router = useRouter();

  const { data: sessions, isLoading } = useQuery({
    queryKey: ["mySessions"],
    queryFn: () => chatService.getMySessions(),
  });

  return (
    <DashboardLayout title="Chat History">
      <div className="space-y-6">

        <div>
          <h2 className="text-2xl font-semibold">Chat History</h2>
          <p className="text-muted-foreground text-sm mt-1">
            Your chat on each task
          </p>
        </div>

        {isLoading ? (
          <p className="text-muted-foreground text-sm">Loading...</p>
        ) : !sessions?.length ? (
          <div className="flex flex-col items-center justify-center py-16 text-center border rounded-lg">
            <MessageSquare className="w-10 h-10 text-muted-foreground mb-3" />
            <p className="font-medium">No chats yet</p>
            <p className="text-sm text-muted-foreground mt-1">
              Start a chat from a task page
            </p>
          </div>
        ) : (
          <div className="space-y-2">
            {sessions.map((session) => (
              <div
                key={session.id}
                className="flex items-center justify-between border rounded-lg bg-card p-4 hover:bg-muted/50 cursor-pointer transition-colors"
                onClick={() => router.push(`/chat/${session.id}`)}
              >
                <div className="space-y-0.5">
                  <p className="font-medium text-sm">{session.task_title ?? "Task"}</p>
                  <p className="text-xs text-muted-foreground">
                    Started {new Date(session.created_at).toLocaleDateString()}
                  </p>
                </div>
                <Badge variant={STATUS_VARIANT[session.status]}>{STATUS_LABEL[session.status]}</Badge>
              </div>
            ))}
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}

// Another role gets the no-access page (WP-13b access sweep).
export default function Page() {
  return <RequireRole allow={isStudent}><ChatSessionsPage /></RequireRole>;
}
