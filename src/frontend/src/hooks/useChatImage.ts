"use client";

import { useQuery } from "@tanstack/react-query";

import { chatService } from "@/services/chat.service";

/** A chat image as a blob: URL, fetched with the session (the CSP shows
 *  images as blob: URLs, never by pointing <img> at the API). The
 *  composer's own previews are blob: URLs already. An image never changes,
 *  so the URL is kept for the page's life. */
export function useChatImage(src: string): { url: string | null; failed: boolean } {
  const local = src.startsWith("blob:");
  const { data, isError } = useQuery({
    queryKey: ["chatImage", src],
    queryFn: async () => URL.createObjectURL(await chatService.getImage(src)),
    enabled: !local,
    staleTime: Infinity,
    gcTime: Infinity,
    retry: 1,
  });
  return { url: local ? src : data ?? null, failed: isError };
}
