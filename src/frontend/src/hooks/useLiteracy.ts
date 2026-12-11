"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyAttempt, LiteracyTestAnswer, LiteracyTestView } from "@/types/literacy.types";

export const literacyKeys = {
  results: ["literacyResults"] as const,
  attempt: (id: string) => ["literacyAttempt", id] as const,
  test: ["literacyTest"] as const,
  studentDashboard: ["studentDashboard"] as const,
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

/** The student's own literacy test (D-019, D-020). */
export function useLiteracyTest() {
  return useQuery({ queryKey: literacyKeys.test, queryFn: literacyService.test, refetchOnWindowFocus: false });
}

// Starting and submitting replace the page's data. Submitting opens the
// gate at once (G-1), so who the user is and their Dashboard refresh too.
export function useLiteracyTestMutations() {
  const queryClient = useQueryClient();
  const show = (view: LiteracyTestView) => queryClient.setQueryData(literacyKeys.test, view);
  return {
    start: useMutation({ mutationFn: literacyService.startTest, onSuccess: show }),
    save: useMutation({
      mutationFn: ({ position, answer }: { position: number; answer: LiteracyTestAnswer }) =>
        literacyService.saveAnswer(position, answer),
    }),
    submit: useMutation({
      mutationFn: literacyService.submitTest,
      onSuccess: (view: LiteracyTestView) => {
        show(view);
        for (const key of [["currentUser"], literacyKeys.studentDashboard]) {
          queryClient.invalidateQueries({ queryKey: key });
        }
      },
    }),
  };
}

export function useStudentDashboard() {
  return useQuery({ queryKey: literacyKeys.studentDashboard, queryFn: literacyService.studentDashboard });
}
