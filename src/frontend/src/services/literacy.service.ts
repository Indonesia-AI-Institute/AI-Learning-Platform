import api from "@/lib/api";
import type {
  LiteracyBank,
  LiteracyBankFilter,
  LiteracyQuestion,
  LiteracyQuestionInput,
  LiteracyTeacher,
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

  // The question bank, admins only (A-7, D-026).
  questions: async (filter: LiteracyBankFilter): Promise<LiteracyBank> =>
    (await api.get<LiteracyBank>("/admin/literacy/questions", { params: filter })).data,

  question: async (id: string): Promise<LiteracyQuestion> =>
    (await api.get<LiteracyQuestion>(`/admin/literacy/questions/${id}`)).data,

  createQuestion: async (data: LiteracyQuestionInput): Promise<LiteracyQuestion> =>
    (await api.post<LiteracyQuestion>("/admin/literacy/questions", data)).data,

  updateQuestion: async (id: string, data: LiteracyQuestionInput): Promise<LiteracyQuestion> =>
    (await api.put<LiteracyQuestion>(`/admin/literacy/questions/${id}`, data)).data,

  deleteQuestion: async (id: string): Promise<void> => {
    await api.delete(`/admin/literacy/questions/${id}`);
  },

  /** Uploads an image for the question being edited: its url is what the
   *  question's <img src> holds (/literacy-images/<id>). */
  uploadImage: async (file: File): Promise<{ id: string; url: string }> => {
    const form = new FormData();
    form.append("file", file);
    return (
      await api.post<{ id: string; url: string }>("/admin/literacy/images", form, {
        headers: { "Content-Type": "multipart/form-data" },
      })
    ).data;
  },

  /** A question image's bytes, read with the session (shown as a blob: URL). */
  image: async (id: string): Promise<Blob> => (await api.get<Blob>(`/literacy-images/${id}`, { responseType: "blob" })).data,

  // The Graders tab (A-8): every active teacher, and the graders set.
  teachers: async (): Promise<LiteracyTeacher[]> => (await api.get<LiteracyTeacher[]>("/admin/literacy/teachers")).data,

  setGraders: async (userIds: string[]): Promise<unknown> =>
    (await api.put("/admin/literacy/graders", { user_ids: userIds })).data,
};
