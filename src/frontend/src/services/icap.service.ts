import api from "@/lib/api";
import type { ChatList, ChatListQuery, ChatReview, RevisionInput } from "@/types/icap.types";

// The Chats tab, the review modal and the teacher's revision (WP-6): the
// class owner and the Admin only.
export const icapService = {
  listChats: async (classId: string, query: ChatListQuery): Promise<ChatList> => {
    const params: Record<string, string | number> = { skip: query.skip, limit: query.limit };
    if (query.search) params.search = query.search;
    if (query.task_id) params.task_id = query.task_id;
    if (query.classifier && query.classifier !== "all") params.classifier = query.classifier;
    return (await api.get<ChatList>(`/classes/${classId}/chats`, { params })).data;
  },

  getReview: async (chatId: string): Promise<ChatReview> =>
    (await api.get<ChatReview>(`/chats/${chatId}/review`)).data,

  revise: async (chatId: string, data: RevisionInput): Promise<ChatReview> =>
    (await api.put<ChatReview>(`/chats/${chatId}/revision`, data)).data,
};
