"use client";

import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { ArrowLeft, StopCircle } from "lucide-react";
import { ChatSession } from "@/types/chat.types";
import { Badge } from "@/components/ui/badge";

interface ChatHeaderProps {
  session: ChatSession;
  onEndSession: () => void;
  isEnding: boolean;
}

export function ChatHeader({ session, onEndSession, isEnding }: ChatHeaderProps) {
  const router = useRouter();

  return (
    <div className="flex items-center justify-between px-4 py-3 border-b bg-background">
      <div className="flex items-center gap-3">
        <Button
          variant="ghost"
          size="icon"
          onClick={() => router.back()}
          className="shrink-0"
        >
          <ArrowLeft className="w-4 h-4" />
        </Button>
        <div>
          <p className="font-medium text-sm">
            {session.title ?? "Untitled session"}
          </p>
          <Badge variant={session.is_active ? "success" : "neutral"} dot={session.is_active}>
            {session.is_active ? "Active" : "Ended"}
          </Badge>
        </div>
      </div>

      {session.is_active && (
        <Button
          size="sm"
          variant="secondary"
          onClick={onEndSession}
          disabled={isEnding}
        >
          <StopCircle className="w-4 h-4" />
          {isEnding ? "Ending..." : "End session"}
        </Button>
      )}
    </div>
  );
}