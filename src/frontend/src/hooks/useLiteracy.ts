"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyAttempt } from "@/types/literacy.types";

export const literacyKeys = {
  results: ["literacyResults"] as const,
  attempt: (id: string) => ["literacyAttempt", id] as const,
};

// A grade change moves the attempt's total, the results list (total and
// review status), the teachers' literacy average and the class lists'
// Literacy Score, so all of them refresh.
export function useGradeMutations(attemptId: string) {
  const queryClient = useQueryClient();
  const done = (attempt: LiteracyAttempt) => {
    queryClient.setQueryData(literacyKeys.attempt(attemptId), attempt);
    for (const key of [literacyKeys.results, ["teacherDashboard"], ["adminClassStudents"]]) {
      queryClient.invalidateQueries({ queryKey: key });
    }
  };
  return {
    revise: useMutation({
      mutationFn: ({ answerId, score, reason }: { answerId: string; score: number; reason: string }) =>
        literacyService.revise(attemptId, answerId, { score, reason }),
      onSuccess: done,
    }),
    restore: useMutation({
      mutationFn: (answerId: string) => literacyService.restore(attemptId, answerId),
      onSuccess: done,
    }),
  };
}
