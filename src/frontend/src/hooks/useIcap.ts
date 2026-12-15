"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { icapService } from "@/services/icap.service";
import type { ChatListQuery, RevisionInput } from "@/types/icap.types";

export const icapKeys = {
  chats: (classId: string, query: ChatListQuery) => ["classChats", classId, query] as const,
  review: (chatId: string) => ["chatReview", chatId] as const,
};

export function useClassChats(classId: string, query: ChatListQuery, enabled = true) {
  return useQuery({
    queryKey: icapKeys.chats(classId, query),
    queryFn: () => icapService.listChats(classId, query),
    placeholderData: keepPreviousData,
    enabled,
  });
}

export function useChatReview(chatId: string | null) {
  return useQuery({
    queryKey: icapKeys.review(chatId ?? ""),
    queryFn: () => icapService.getReview(chatId!),
    enabled: !!chatId,
  });
}

// A revision changes the row's level and classifier, so the Chats tab is
// refetched with the modal.
export function useReviseChat(chatId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (data: RevisionInput) => icapService.revise(chatId, data),
    onSuccess: (review) => {
      queryClient.setQueryData(icapKeys.review(chatId), review);
      queryClient.invalidateQueries({ queryKey: ["classChats"] });
    },
  });
}
