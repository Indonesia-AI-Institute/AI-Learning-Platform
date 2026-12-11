import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { chatService } from "@/services/chat.service";
import type { ChatSession } from "@/types/chat.types";

/** Start / Continue / View chat (SS-2, SS-3): opens the student's one chat. */
export function useOpenChat(taskId: string) {
  const router = useRouter();
  return useMutation({
    mutationFn: () => chatService.openChat(taskId),
    onSuccess: (chat) => router.push(`/chat/${chat.id}`),
  });
}

/** Complete task (S-6): refreshes every place that shows the status. */
export function useCompleteTask() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (chatId: string) => chatService.completeTask(chatId),
    onSuccess: (chat: ChatSession) => {
      queryClient.setQueryData(["session", chat.id], chat);
      queryClient.invalidateQueries({ queryKey: ["tasksByClass"] });
      queryClient.invalidateQueries({ queryKey: ["task", chat.task_id] });
      queryClient.invalidateQueries({ queryKey: ["mySessions"] });
    },
  });
}
