import type { ClassState } from "@/types/catalog.types";

/** An attempt's review status, from its essays' PRD statuses (D-013). */
export type ReviewStatus = "needs_manual_grading" | "grading" | "ai_graded" | "revised";

/** An essay's grading status (PRD p.17). */
export type GradingStatus = "PENDING" | "AI_GRADED" | "REVISED" | "FAILED";

export interface LiteracyResult {
  attempt_id: string;
  student_id: string;
  full_name: string;
  id_number: string | null;
  mc_score: number;
  mc_max: number;
  essay_score: number;
  essay_max: number;
  is_final: boolean;
  /** Whole percentage; null until the score is final. */
  total: number | null;
  review_status: ReviewStatus;
  submitted_at: string;
}

export interface LiteracyClassOption {
  id: string;
  name: string;
  students: number;
}

export interface LiteracyResults {
  can_grade: boolean;
  /** The class filter applied: "mine", "all" or a class ID. */
  class: string;
  tiles: { submitted: number; needs_grading: number; students: number };
  classes: LiteracyClassOption[];
  items: LiteracyResult[];
  total: number;
  skip: number;
  limit: number;
}

export interface LiteracyResultsFilter {
  class?: string;
  q?: string;
  status?: ReviewStatus;
  skip: number;
  limit: number;
}

export interface LiteracyAnswer {
  id: string;
  position: number;
  type: "MCQ" | "ESSAY";
  /** Sanitised HTML. */
  prompt: string;
  options: string[];
  correct_index: number | null;
  chosen_index: number | null;
  max_score: number;
  auto_score: number | null;
  /** What the answer counts now; null while an essay has no grade. */
  score: number | null;
  essay_text: string | null;
  grading_status: GradingStatus | null;
  ai_score: number | null;
  ai_feedback: string | null;
  revised_score: number | null;
  revision_reason: string | null;
  revised_by_name: string | null;
  revised_at: string | null;
}

export interface LiteracyAttempt {
  id: string;
  student: { id: string; full_name: string; id_number: string | null };
  class_names: string[];
  submitted_at: string | null;
  mc_score: number;
  mc_max: number;
  essay_score: number;
  essay_max: number;
  is_final: boolean;
  total: number | null;
  review_status: ReviewStatus;
  answers: LiteracyAnswer[];
  /** False for a teacher who is not a grader: read only (D-037). */
  can_revise: boolean;
}

export interface TeacherDashboardData {
  classes: number;
  classes_by_state: Partial<Record<ClassState, number>>;
  students: number;
  chats_today: number;
  literacy_average: number | null;
  literacy_count: number;
  my_classes: {
    id: string;
    name: string;
    description: string | null;
    state: ClassState;
    tasks: number;
    students: number;
  }[];
  recent_chats: {
    session_id: string;
    student_name: string;
    task_title: string;
    class_name: string;
    at: string;
  }[];
}

// The student's literacy test (D-019, D-020). Questions never carry the
// answer key or the rubric.

export type LiteracyQuestionType = "MCQ" | "ESSAY";

export interface LiteracyTestQuestion {
  position: number;
  type: LiteracyQuestionType;
  /** The question's sanitised HTML, rendered through lib/richText. */
  prompt: string;
  options: string[];
  max_score: number;
  chosen_index: number | null;
  essay_text: string | null;
}

/** After submitting: essay points and the total only once final (D-019). */
export interface LiteracyTestResult {
  mc_score: number;
  mc_max: number;
  essay_score: number | null;
  essay_max: number;
  blank: number;
  final: boolean;
  total: number | null;
  submitted_at: string;
}

export type LiteracyTestState = "not_started" | "in_progress" | "submitted";

export interface LiteracyTestView {
  state: LiteracyTestState;
  /** False while the bank has no question to take. */
  ready: boolean;
  questions: LiteracyTestQuestion[];
  result: LiteracyTestResult | null;
}

/** One answer: a choice or essay text; null clears it. */
export type LiteracyTestAnswer = { chosen_index: number | null } | { essay_text: string | null };

export interface StudentDashboardTask {
  id: string;
  title: string;
  class_id: string;
  class_name: string;
  due_date: string | null;
}

export interface StudentDashboardChat {
  session_id: string;
  task_id: string;
  task_title: string;
  class_id: string;
  class_name: string;
  messages: number;
  at: string;
}

export interface StudentDashboardData {
  active_classes: number;
  ongoing_tasks: number;
  literacy: LiteracyTestView;
  upcoming_tasks: StudentDashboardTask[];
  recent_chats: StudentDashboardChat[];
}

// The question bank an admin authors (A-7, D-026).

export interface LiteracyQuestionSummary {
  id: string;
  /** Q-1001: the question's number, for search and support. */
  code: string;
  title: string;
  type: LiteracyQuestionType;
  max_score: number;
  image_count: number;
  updated_at: string;
}

export interface LiteracyBank {
  items: LiteracyQuestionSummary[];
  total: number;
  skip: number;
  limit: number;
  mcq_count: number;
  essay_count: number;
}

export interface LiteracyBankFilter {
  q?: string;
  type?: LiteracyQuestionType;
  skip: number;
  limit: number;
}

export interface LiteracyQuestion extends LiteracyQuestionSummary {
  /** Sanitised HTML; images as /literacy-images/<id>. */
  prompt: string;
  options: string[];
  correct_index: number | null;
  rubric: string | null;
}

export interface LiteracyQuestionInput {
  title: string;
  type: LiteracyQuestionType;
  prompt: string;
  max_score: number;
  options?: string[];
  correct_index?: number | null;
  rubric?: string | null;
}

/** A teacher in the Graders tab (A-8). */
export interface LiteracyTeacher {
  user_id: string;
  full_name: string;
  email: string;
  classes: string[];
  revisions: number;
  is_grader: boolean;
}
