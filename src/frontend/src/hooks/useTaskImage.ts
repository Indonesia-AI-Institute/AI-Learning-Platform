"use client";

import { useQuery } from "@tanstack/react-query";

import { literacyService } from "@/services/literacy.service";
import { taskImageService } from "@/services/taskImage.service";

/** A task image as a blob: URL, fetched with the session (D-012, E-1).
 *  An image never changes (an edit uploads a new one with a new id), so
 *  the URL is made once and kept for the page's life: revoking it when a
 *  component unmounts would break the next one that shows the same image. */
export function useTaskImage(id: string): { url: string | null; failed: boolean } {
  const { data, isError } = useQuery({
    queryKey: ["taskImage", id],
    queryFn: async () => URL.createObjectURL(await taskImageService.get(id)),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: 1,
  });
  return { url: data ?? null, failed: isError };
}

/** A literacy question's image (D-026 Q-4), the same way. */
export function useLiteracyImage(id: string): { url: string | null; failed: boolean } {
  const { data, isError } = useQuery({
    queryKey: ["literacyImage", id],
    queryFn: async () => URL.createObjectURL(await literacyService.image(id)),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: 1,
  });
  return { url: data ?? null, failed: isError };
}
