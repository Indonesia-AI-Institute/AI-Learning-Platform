import api from "@/lib/api";
import type {
  LiteracyAttempt,
  LiteracyResults,
  LiteracyResultsFilter,
  LiteracyTestAnswer,
  LiteracyTestView,
  StudentDashboardData,
  TeacherDashboardData,
} from "@/types/literacy.types";

// The teacher dashboard and the literacy results (D-013): teachers and
// admins; the attempt page and revisions need a grader (AS-6).
export const literacyService = {
  teacherDashboard: async (): Promise<TeacherDashboardData> =>
    (await api.get<TeacherDashboardData>("/teacher/dashboard")).data,

  results: async (filter: LiteracyResultsFilter): Promise<LiteracyResults> =>
    (await api.get<LiteracyResults>("/literacy/results", { params: filter })).data,

  attempt: async (id: string): Promise<LiteracyAttempt> =>
    (await api.get<LiteracyAttempt>(`/literacy/attempts/${id}`)).data,

  revise: async (attemptId: string, answerId: string, data: { score: number; reason: string }): Promise<LiteracyAttempt> =>
    (await api.put<LiteracyAttempt>(`/literacy/attempts/${attemptId}/answers/${answerId}/revision`, data)).data,

  restore: async (attemptId: string, answerId: string): Promise<LiteracyAttempt> =>
    (await api.delete<LiteracyAttempt>(`/literacy/attempts/${attemptId}/answers/${answerId}/revision`)).data,

  // The student's own test (D-019, D-020) and Dashboard.
  test: async (): Promise<LiteracyTestView> =>
    (await api.get<LiteracyTestView>("/literacy/test")).data,

  startTest: async (): Promise<LiteracyTestView> =>
    (await api.post<LiteracyTestView>("/literacy/test/start")).data,

  saveAnswer: async (position: number, answer: LiteracyTestAnswer): Promise<{ position: number; saved_at: string }> =>
    (await api.put<{ position: number; saved_at: string }>(`/literacy/test/answers/${position}`, answer)).data,

  submitTest: async (): Promise<LiteracyTestView> =>
    (await api.post<LiteracyTestView>("/literacy/test/submit")).data,

  studentDashboard: async (): Promise<StudentDashboardData> =>
    (await api.get<StudentDashboardData>("/student/dashboard")).data,
};
