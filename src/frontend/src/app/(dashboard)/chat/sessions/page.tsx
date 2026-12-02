"use client";

import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Badge } from "@/components/ui/badge";
import { chatService } from "@/services/chat.service";
import { MessageSquare } from "lucide-react";

export default function ChatSessionsPage() {
  const router = useRouter();

  const { data: sessions, isLoading } = useQuery({
    queryKey: ["mySessions"],
    queryFn: () => chatService.getMySessions(),
  });

  const activeSessions = sessions?.filter((s) => s.is_active) ?? [];
  const endedSessions = sessions?.filter((s) => !s.is_active) ?? [];

  return (
    <DashboardLayout title="Chat History">
      <div className="space-y-6">

        <div>
          <h2 className="text-2xl font-semibold">Chat History</h2>
          <p className="text-muted-foreground text-sm mt-1">
            All your AI chat sessions
          </p>
        </div>

        {isLoading ? (
          <p className="text-muted-foreground text-sm">Loading...</p>
        ) : !sessions?.length ? (
          <div className="flex flex-col items-center justify-center py-16 text-center border rounded-lg">
            <MessageSquare className="w-10 h-10 text-muted-foreground mb-3" />
            <p className="font-medium">No sessions yet</p>
            <p className="text-sm text-muted-foreground mt-1">
              Start a chat from a task page
            </p>
          </div>
        ) : (
          <div className="space-y-6">

            {/* Active sessions */}
            {activeSessions.length > 0 && (
              <div className="space-y-2">
                <p className="type-label">
                  Active
                </p>
                {activeSessions.map((session) => (
                  <div
                    key={session.id}
                    className="flex items-center justify-between border rounded-lg bg-card p-4 hover:bg-muted/50 cursor-pointer transition-colors"
                    onClick={() => router.push(`/chat/${session.id}`)}
                  >
                    <div className="space-y-0.5">
                      <p className="font-medium text-sm">
                        {session.title ?? "Untitled session"}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        Started {new Date(session.created_at).toLocaleDateString()}
                      </p>
                    </div>
                    <Badge variant="success" dot>
                      Active
                    </Badge>
                  </div>
                ))}
              </div>
            )}

            {/* Ended sessions */}
            {endedSessions.length > 0 && (
              <div className="space-y-2">
                <p className="type-label">
                  Ended
                </p>
                {endedSessions.map((session) => (
                  <div
                    key={session.id}
                    className="flex items-center justify-between border rounded-lg bg-card p-4 hover:bg-muted/50 cursor-pointer transition-colors"
                    onClick={() => router.push(`/tasks/${session.task_id}`)}
                  >
                    <div className="space-y-0.5">
                      <p className="font-medium text-sm">
                        {session.title ?? "Untitled session"}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        Ended{" "}
                        {session.ended_at
                          ? new Date(session.ended_at).toLocaleDateString()
                          : "—"}
                      </p>
                    </div>
                    <Badge variant="neutral">
                      Ended
                    </Badge>
                  </div>
                ))}
              </div>
            )}

          </div>
        )}
      </div>
    </DashboardLayout>
  );
}